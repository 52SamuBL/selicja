package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"syscall"
	"unsafe"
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
func br(formato string, v float64) string {
	return strings.Replace(fmt.Sprintf(formato, v), ".", ",", 1)
}

func (m *Modelo) Value(row, col int) interface{} {
	l := m.linhas[row]
	switch col {
	case 0:
		return l.MesAno
	case 1:
		return br("%.2f", l.Percentual) + "%"
	case 2:
		return br("%.6f", l.FatorMes)
	case 3:
		return br("%.6f", l.FatorAcum)
	case 4:
		return br("%.4f", l.Sigec)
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

// corDoTema lê a cor de destaque do tema do Windows e devolve um tom claro dela.
func corDoTema() walk.Color {
	advapi := syscall.NewLazyDLL("advapi32.dll")
	abrir := advapi.NewProc("RegOpenKeyExW")
	ler := advapi.NewProc("RegQueryValueExW")
	fechar := advapi.NewProc("RegCloseKey")
	caminho, _ := syscall.UTF16PtrFromString(`Software\Microsoft\Windows\DWM`)
	var chave uintptr
	r, _, _ := abrir.Call(uintptr(0x80000001), uintptr(unsafe.Pointer(caminho)), 0, 0x20019, uintptr(unsafe.Pointer(&chave)))
	if r != 0 {
		return walk.RGB(246, 248, 232)
	}
	defer fechar.Call(chave)
	nome, _ := syscall.UTF16PtrFromString("AccentColor")
	var valor uint32
	tamanho := uint32(4)
	r, _, _ = ler.Call(chave, uintptr(unsafe.Pointer(nome)), 0, 0, uintptr(unsafe.Pointer(&valor)), uintptr(unsafe.Pointer(&tamanho)))
	if r != 0 {
		return walk.RGB(246, 248, 232)
	}
	vermelho := float64(valor & 0xFF)
	verde := float64((valor >> 8) & 0xFF)
	azul := float64((valor >> 16) & 0xFF)
	claro := func(c float64) byte { return byte(c + (255-c)*0.88) }
	return walk.RGB(claro(vermelho), claro(verde), claro(azul))
}

func main() {
	modelo := &Modelo{}
	var mw *walk.MainWindow
	var mesIni, mesFim *walk.ComboBox
	var anoIni, anoFim *walk.NumberEdit
	var status *walk.Label
	var tabela *walk.TableView
	var modo *walk.ComboBox
	var coluna *walk.ComboBox

	agora := time.Now()
	// Último mês da série: sempre o mês anterior ao mês da consulta.
	ultimo := time.Date(agora.Year(), agora.Month(), 1, 0, 0, 0, 0, time.Local).AddDate(0, -1, 0)

	copiar := func(texto string) bool {
		if err := copiarWindows(texto); err != nil {
			status.SetText("Erro ao copiar: " + err.Error())
			return false
		}
		return true
	}
	linhaTexto := func(l Linha) string {
		return fmt.Sprintf("%s\t%s%%\t%s\t%s\t%s", l.MesAno, br("%.2f", l.Percentual), br("%.6f", l.FatorMes), br("%.6f", l.FatorAcum), br("%.4f", l.Sigec))
	}
	celulaTexto := func(l Linha, col int) string {
		switch col {
		case 0:
			return l.MesAno
		case 1:
			return br("%.2f", l.Percentual)
		case 2:
			return br("%.6f", l.FatorMes)
		case 3:
			return br("%.6f", l.FatorAcum)
		default:
			return br("%.4f", l.Sigec)
		}
	}
	copiarCelula := func() {
		i := tabela.CurrentIndex()
		if i < 0 || i >= len(modelo.linhas) {
			status.SetText("Selecione uma linha na tabela para copiar a célula.")
			return
		}
		texto := celulaTexto(modelo.linhas[i], coluna.CurrentIndex())
		if copiar(texto) {
			status.SetText("Célula copiada: " + texto)
		}
	}
	copiarLinha := func() {
		i := tabela.CurrentIndex()
		if i < 0 || i >= len(modelo.linhas) {
			status.SetText("Selecione uma linha na tabela para copiar.")
			return
		}
		if copiar(linhaTexto(modelo.linhas[i])) {
			status.SetText("Linha copiada: " + modelo.linhas[i].MesAno)
		}
	}
	copiarTudo := func() {
		var partes []string
		for _, l := range modelo.linhas {
			partes = append(partes, linhaTexto(l))
		}
		if copiar(strings.Join(partes, "\r\n")) {
			status.SetText(fmt.Sprintf("%d linhas copiadas.", len(partes)))
		}
	}

	consultar := func() {
		mi, ai := mesIni.CurrentIndex()+1, int(anoIni.Value())
		mf, af := mesFim.CurrentIndex()+1, int(anoFim.Value())
		if ai < 1998 || af < 1998 {
			status.SetText("A série começa em 1998. Informe anos a partir de 1998.")
			return
		}
		inicio := time.Date(ai, time.Month(mi), 1, 0, 0, 0, 0, time.Local)
		fim := time.Date(af, time.Month(mf), 1, 0, 0, 0, 0, time.Local)
		mesCorrente := time.Date(agora.Year(), agora.Month(), 1, 0, 0, 0, 0, time.Local)
		if fim.After(mesCorrente) {
			fim = mesCorrente
		}
		incluiCorrente := fim.Equal(mesCorrente)
		if fim.After(inicio.AddDate(10, 0, 0)) {
			status.SetText("Período máximo de consulta: 10 anos. Reduza o período.")
			return
		}
		if inicio.After(fim) {
			status.SetText("Mês inicial posterior ao mês final (o último mês é sempre o anterior ao da consulta).")
			return
		}
		status.SetText("Consultando o Banco Central (série 4390)...")
		go func() {
			// O mês corrente não existe na interface do Banco Central:
			// consultar só até o mês anterior e acrescentar o índice 1.
			fimConsulta := fim
			if incluiCorrente {
				fimConsulta = fim.AddDate(0, -1, 0)
			}
			var regs []Registro
			var err error
			if !fimConsulta.Before(inicio) {
				regs, err = buscarSerie(4390, inicio, fimConsulta)
			}
			var diarios []Registro
			if err == nil {
				// A série diária aceita janela máxima de 10 anos (erro 406);
				// buscar em janelas de até 9 anos.
				fimDiario := fimConsulta.AddDate(0, 1, -1)
				for ini := inicio; !ini.After(fimDiario) && err == nil; {
					fimJanela := ini.AddDate(9, 0, -1)
					if fimJanela.After(fimDiario) {
						fimJanela = fimDiario
					}
					var parte []Registro
					parte, err = buscarSerie(11, ini, fimJanela)
					diarios = append(diarios, parte...)
					ini = fimJanela.AddDate(0, 0, 1)
				}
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
				if incluiCorrente {
					// Mês da consulta: acumula com índice 1 (1,00%), na forma
					// do art. 37-A da Lei 10.522/2002 c/c art. 61, § 3º, da
					// Lei 9.430/1996: Selic até o mês anterior e 1% no mês
					// do pagamento.
					acumCorrente := 1.01
					if len(modelo.linhas) > 0 {
						acumCorrente = modelo.linhas[len(modelo.linhas)-1].FatorAcum * 1.01
					}
					modelo.linhas = append(modelo.linhas, Linha{
						MesAno:     fmt.Sprintf("%02d/%d", int(agora.Month()), agora.Year()),
						Percentual: 1,
						FatorMes:   1.01,
						FatorAcum:  acumCorrente,
						Sigec:      1,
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

	corTema := corDoTema()
	err := MainWindow{
		Background: SolidColorBrush{Color: corTema},
		AssignTo: &mw,
		Title:    "SelicJá 1.7.0 — Selic e índice SIGEC (séries 4390 e 11 do Banco Central)",
		MinSize:  Size{Width: 760, Height: 480},
		MaxSize:  Size{Width: 1200, Height: 900},
		Size:     Size{Width: 900, Height: 600},
		Layout:   VBox{},
		Children: []Widget{
			Composite{
				Layout: HBox{},
				Children: []Widget{
					Label{Text: "Mês inicial:"},
					ComboBox{AssignTo: &mesIni, Model: []string{"janeiro","fevereiro","março","abril","maio","junho","julho","agosto","setembro","outubro","novembro","dezembro"}, CurrentIndex: int(agora.Month()) - 1},
					NumberEdit{AssignTo: &anoIni, MinValue: 1998, MaxValue: 2100, Decimals: 0},
					Label{Text: "Mês final:"},
					ComboBox{AssignTo: &mesFim, Model: []string{"janeiro","fevereiro","março","abril","maio","junho","julho","agosto","setembro","outubro","novembro","dezembro"}, CurrentIndex: int(agora.Month()) - 1},
					NumberEdit{AssignTo: &anoFim, MinValue: 1998, MaxValue: 2100, Decimals: 0},
					ComboBox{AssignTo: &modo, Model: []string{"Mês isolado / período cheio", "Período com mês de referência (fator 1)"}, CurrentIndex: 1},
					PushButton{Text: "Consultar", OnClicked: consultar},
				},
			},
			Label{AssignTo: &status, Text: fmt.Sprintf("Série mensal desde 1998. Último mês disponível: %02d/%d (mês anterior ao da consulta).", int(ultimo.Month()), ultimo.Year())},
			Composite{
				Layout: HBox{},
				Children: []Widget{
					Label{Text: "Coluna:"},
					ComboBox{AssignTo: &coluna, Model: []string{"Mês/Ano", "Percentual", "Fator do mês", "Fator acumulado", "Índice SIGEC"}, CurrentIndex: 4},
					PushButton{Text: "Copiar célula", OnClicked: copiarCelula},
					PushButton{Text: "Copiar linha", OnClicked: copiarLinha},
					PushButton{Text: "Copiar tudo", OnClicked: copiarTudo},
				},
			},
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
	if icone, err := walk.NewIconFromResourceId(2); err == nil {
		mw.SetIcon(icone)
	}
	anoIni.SetValue(float64(agora.Year()))
	anoFim.SetValue(float64(agora.Year()))
	mw.Run()
}

// copiarWindows grava CF_UNICODETEXT e o formato de histórico, para o texto
// aparecer no atalho da área de transferência (Win+V) do Windows 10/11.
func copiarWindows(texto string) error {
	user32 := syscall.NewLazyDLL("user32.dll")
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	open := user32.NewProc("OpenClipboard")
	close_ := user32.NewProc("CloseClipboard")
	empty := user32.NewProc("EmptyClipboard")
	setData := user32.NewProc("SetClipboardData")
	register := user32.NewProc("RegisterClipboardFormatW")
	alloc := kernel32.NewProc("GlobalAlloc")
	lock := kernel32.NewProc("GlobalLock")
	unlock := kernel32.NewProc("GlobalUnlock")
	if r, _, err := open.Call(0); r == 0 {
		return err
	}
	defer close_.Call()
	empty.Call()
	utf16, err := syscall.UTF16FromString(texto)
	if err != nil {
		return err
	}
	h, _, _ := alloc.Call(0x0002, uintptr(len(utf16)*2))
	if h == 0 {
		return fmt.Errorf("GlobalAlloc falhou")
	}
	ptr, _, _ := lock.Call(h)
	copy((*[1 << 20]uint16)(unsafe.Pointer(ptr))[:len(utf16)], utf16)
	unlock.Call(h)
	if r, _, err := setData.Call(13, h); r == 0 { // CF_UNICODETEXT
		return err
	}
	nome, _ := syscall.UTF16PtrFromString("CanIncludeInClipboardHistory")
	formato, _, _ := register.Call(uintptr(unsafe.Pointer(nome)))
	if formato != 0 {
		h2, _, _ := alloc.Call(0x0002, 4)
		ptr2, _, _ := lock.Call(h2)
		*(*uint32)(unsafe.Pointer(ptr2)) = 1
		unlock.Call(h2)
		setData.Call(formato, h2)
	}
	return nil
}
