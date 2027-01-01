package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
)

type Registro struct {
	Data  string `json:"data"`
	Valor string `json:"valor"`
}

type Linha struct {
	MesAno    string
	Percentual float64
	FatorMes  float64
	FatorAcum float64
	Sigec     float64
}

type Modelo struct {
	walk.TableModelBase
	linhas []Linha
}

func (m *Modelo) RowCount() int { return len(m.linhas) }
func (m *Modelo) Value(row, col int) interface{} {
	l := m.linhas[row]
	switch col {
	case 0:
		return l.MesAno
	case 1:
		return fmt.Sprintf("%.2f%%", l.Percentual)
	case 2:
		return fmt.Sprintf("%.6f", l.FatorMes)
	case 3:
		return fmt.Sprintf("%.6f", l.FatorAcum)
	case 4:
		return fmt.Sprintf("%.4f", l.Sigec)
	}
	return ""
}

func buscarSerie(serie int, inicio, fim time.Time) ([]Registro, error) {
	url := fmt.Sprintf("https://api.bcb.gov.br/dados/serie/bcdata.sgs.%d/dados?formato=json&dataInicial=%s&dataFinal=%s", serie,
		inicio.Format("02/01/2006"), fim.Format("02/01/2006"))
	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	corpo, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("Banco Central respondeu %d: %s", resp.StatusCode, strings.TrimSpace(string(corpo)))
	}
	var regs []Registro
	if err := json.Unmarshal(corpo, &regs); err != nil {
		return nil, err
	}
	return regs, nil
}

func main() {
	modelo := &Modelo{}
	var mw *walk.MainWindow
	var mesIni, mesFim *walk.ComboBox
	var anoIni, anoFim *walk.NumberEdit
	var status *walk.Label
	var tabela *walk.TableView
	var modo *walk.ComboBox

	agora := time.Now()
	// Último mês da série: sempre o mês anterior ao mês da consulta.
	ultimo := time.Date(agora.Year(), agora.Month(), 1, 0, 0, 0, 0, time.Local).AddDate(0, -1, 0)

	consultar := func() {
		mi, ai := mesIni.CurrentIndex()+1, int(anoIni.Value())
		mf, af := mesFim.CurrentIndex()+1, int(anoFim.Value())
		if ai < 1998 || af < 1998 {
			status.SetText("A série começa em 1998. Informe anos a partir de 1998.")
			return
		}
		inicio := time.Date(ai, time.Month(mi), 1, 0, 0, 0, 0, time.Local)
		fim := time.Date(af, time.Month(mf), 1, 0, 0, 0, 0, time.Local)
		if fim.After(ultimo) {
			fim = ultimo
		}
		if inicio.After(fim) {
			status.SetText("Mês inicial posterior ao mês final (o último mês é sempre o anterior ao da consulta).")
			return
		}
		status.SetText("Consultando o Banco Central (série 4390)...")
		go func() {
			regs, err := buscarSerie(4390, inicio, fim)
			var diarios []Registro
			if err == nil {
				diarios, err = buscarSerie(11, inicio, fim.AddDate(0, 1, -1))
			}
			mw.Synchronize(func() {
				if err != nil {
					status.SetText("Erro: " + err.Error())
					return
				}
				sort.Slice(regs, func(i, j int) bool { return regs[i].Data < regs[j].Data })
				// Fator mensal preciso: produto diário da série 11 (Selic diária).
				fatorPreciso := map[string]float64{}
				for _, d := range diarios {
					partes := strings.Split(d.Data, "/")
					chave := partes[1] + "/" + partes[2]
					if _, ok := fatorPreciso[chave]; !ok {
						fatorPreciso[chave] = 1
					}
					v, _ := strconv.ParseFloat(d.Valor, 64)
					fatorPreciso[chave] *= 1 + v/100
				}
				modelo.linhas = nil
				acum := 1.0
				for i, r := range regs {
					v, _ := strconv.ParseFloat(r.Valor, 64)
					partes0 := strings.Split(r.Data, "/")
					fator, ok := fatorPreciso[partes0[1]+"/"+partes0[2]]
					if !ok {
						fator = 1 + v/100
					}
					if modo.CurrentIndex() == 1 && i == 0 {
						// Mês de referência (início do período): fator sempre 1,
						// na forma do art. 37-A da Lei 10.522/2002. A acumulação
						// começa no mês seguinte.
						fator = 1.0
						v = 0
					}
					acum *= fator
					partes := strings.Split(r.Data, "/")
					// Índice SIGEC: =ARRED((fator-1)*100; 4). No mês de
					// referência o índice é 1, conforme a documentação.
					sigec := math.Round((fator-1)*100*10000) / 10000
					if modo.CurrentIndex() == 1 && i == 0 {
						sigec = 1
					}
					modelo.linhas = append(modelo.linhas, Linha{
						MesAno:     partes[1] + "/" + partes[2],
						Percentual: v,
						FatorMes:   fator,
						FatorAcum:  acum,
						Sigec:      sigec,
					})
				}
				modelo.PublishRowsReset()
				if len(modelo.linhas) > 0 {
					ult := modelo.linhas[len(modelo.linhas)-1]
					status.SetText(fmt.Sprintf("%d meses. Fator acumulado no período: %.6f (%.2f%%). Último mês: %s, %.2f%%.",
						len(modelo.linhas), ult.FatorAcum, (ult.FatorAcum-1)*100, ult.MesAno, ult.Percentual))
				} else {
					status.SetText("Nenhum dado no período.")
				}
			})
		}()
	}

	err := MainWindow{
		AssignTo: &mw,
		Title:    "SelicJá 1.2.0 — Selic e índice SIGEC (séries 4390 e 11 do Banco Central)",
		MinSize:  Size{Width: 640, Height: 480},
		Layout:   VBox{},
		Children: []Widget{
			Composite{
				Layout: HBox{},
				Children: []Widget{
					Label{Text: "Mês inicial:"},
					ComboBox{AssignTo: &mesIni, Model: []string{"janeiro","fevereiro","março","abril","maio","junho","julho","agosto","setembro","outubro","novembro","dezembro"}, CurrentIndex: 0},
					NumberEdit{AssignTo: &anoIni, MinValue: 1998, MaxValue: 2100, Decimals: 0, Value: 1998},
					Label{Text: "Mês final:"},
					ComboBox{AssignTo: &mesFim, Model: []string{"janeiro","fevereiro","março","abril","maio","junho","julho","agosto","setembro","outubro","novembro","dezembro"}, CurrentIndex: int(ultimo.Month()) - 1},
					NumberEdit{AssignTo: &anoFim, MinValue: 1998, MaxValue: 2100, Decimals: 0, Value: float64(ultimo.Year())},
					ComboBox{AssignTo: &modo, Model: []string{"Mês isolado / período cheio", "Período com mês de referência (fator 1)"}, CurrentIndex: 1},
					PushButton{Text: "Consultar", OnClicked: consultar},
				},
			},
			Label{AssignTo: &status, Text: fmt.Sprintf("Série mensal desde 1998. Último mês disponível: %02d/%d (mês anterior ao da consulta).", int(ultimo.Month()), ultimo.Year())},
			TableView{
				AssignTo: &tabela,
				Model:    modelo,
				Columns: []TableViewColumn{
					{Title: "Mês/Ano", Width: 100},
					{Title: "Percentual no mês", Width: 150},
					{Title: "Fator do mês", Width: 130},
					{Title: "Fator acumulado", Width: 150},
					{Title: "Índice SIGEC", Width: 120},
				},
			},
		},
	}.Create()
	if err != nil {
		os.WriteFile("SelicJa-erro.txt", []byte(err.Error()), 0644)
		walk.MsgBox(nil, "SelicJá", "Erro ao abrir: "+err.Error(), walk.MsgBoxIconError)
		return
	}
	consultar()
	mw.Run()
}
