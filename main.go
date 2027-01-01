package main

import (
	"encoding/json"
	"fmt"
	"image/color"
	"io"
	"math"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"gioui.org/app"
	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type Registro struct {
	Data  string `json:"data"`
	Valor string `json:"valor"`
}

type Linha struct {
	MesAno     string
	Percentual float64
	FatorMes   float64
	FatorAcum  float64
	Sigec      float64
}

func br(formato string, v float64) string {
	return strings.Replace(fmt.Sprintf(formato, v), ".", ",", 1)
}

func buscarSerie(serie int, inicio, fim time.Time) ([]Registro, error) {
	url := fmt.Sprintf("https://api.bcb.gov.br/dados/serie/bcdata.sgs.%d/dados?formato=json&dataInicial=%s&dataFinal=%s",
		serie, inicio.Format("02/01/2006"), fim.Format("02/01/2006"))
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
		return nil, fmt.Errorf("Banco Central respondeu %d", resp.StatusCode)
	}
	var regs []Registro
	if err := json.Unmarshal(corpo, &regs); err != nil {
		return nil, err
	}
	return regs, nil
}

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
	ptr, _, _ := lock.Call(h)
	copy((*[1 << 20]uint16)(unsafe.Pointer(ptr))[:len(utf16)], utf16)
	unlock.Call(h)
	if r, _, err := setData.Call(13, h); r == 0 {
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

var meses = []string{"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto", "setembro", "outubro", "novembro", "dezembro"}

func main() {
	go func() {
		w := new(app.Window)
		w.Option(app.Title("SelicJá 1.6.0 — Selic e índice SIGEC (séries 4390 e 11 do Banco Central)"),
			app.Size(unit.Dp(900), unit.Dp(600)), app.MaxSize(unit.Dp(1200), unit.Dp(900)))
		if err := executar(w); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}()
	app.Main()
}

func executar(w *app.Window) error {
	tema := material.NewTheme()
	tema.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	tema.Palette.Bg = color.NRGBA{R: 243, G: 243, B: 243, A: 255}
	tema.Palette.Fg = color.NRGBA{R: 20, G: 20, B: 20, A: 255}
	tema.Palette.ContrastBg = color.NRGBA{R: 0, G: 103, B: 192, A: 255}
	tema.Palette.ContrastFg = color.NRGBA{R: 255, G: 255, B: 255, A: 255}

	agora := time.Now()
	mesIni, mesFim := int(agora.Month())-1, int(agora.Month())-1
	anoIni := &widget.Editor{SingleLine: true}
	anoFim := &widget.Editor{SingleLine: true}
	anoIni.SetText(strconv.Itoa(agora.Year()))
	anoFim.SetText(strconv.Itoa(agora.Year()))
	modoReferencia := true
	status := "Mês e ano correntes como critério. O mês da consulta acumula com índice 1."
	var linhas []Linha
	selecionada := -1
	coluna := 4
	colunas := []string{"Mês/Ano", "Percentual", "Fator do mês", "Fator acumulado", "Índice SIGEC"}

	var btnMesIni, btnMesFim, btnModo, btnConsultar, btnColuna, btnCelula, btnLinha, btnTudo widget.Clickable
	var cliques []widget.Clickable
	lista := &widget.List{List: layout.List{Axis: layout.Vertical}}
	var ops op.Ops

	linhaTexto := func(l Linha) string {
		return fmt.Sprintf("%s\t%s%%\t%s\t%s\t%s", l.MesAno, br("%.2f", l.Percentual), br("%.6f", l.FatorMes), br("%.6f", l.FatorAcum), br("%.4f", l.Sigec))
	}
	celulaTexto := func(l Linha) string {
		switch coluna {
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

	consultar := func() {
		ai, _ := strconv.Atoi(anoIni.Text())
		af, _ := strconv.Atoi(anoFim.Text())
		if ai < 1998 || af < 1998 {
			status = "A série começa em 1998."
			return
		}
		inicio := time.Date(ai, time.Month(mesIni+1), 1, 0, 0, 0, 0, time.Local)
		fim := time.Date(af, time.Month(mesFim+1), 1, 0, 0, 0, 0, time.Local)
		mesCorrente := time.Date(agora.Year(), agora.Month(), 1, 0, 0, 0, 0, time.Local)
		if fim.After(mesCorrente) {
			fim = mesCorrente
		}
		if fim.After(inicio.AddDate(10, 0, 0)) {
			status = "Período máximo de consulta: 10 anos."
			return
		}
		if inicio.After(fim) {
			status = "Mês inicial posterior ao mês final."
			return
		}
		incluiCorrente := fim.Equal(mesCorrente)
		status = "Consultando o Banco Central..."
		go func() {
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
			if err == nil && !fimConsulta.Before(inicio) {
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
			if err != nil {
				status = "Erro: " + err.Error()
				w.Invalidate()
				return
			}
			sort.Slice(regs, func(i, j int) bool { return regs[i].Data < regs[j].Data })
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
			linhas = nil
			acum := 1.0
			for i, r := range regs {
				v, _ := strconv.ParseFloat(r.Valor, 64)
				partes := strings.Split(r.Data, "/")
				fator, ok := fatorPreciso[partes[1]+"/"+partes[2]]
				if !ok {
					fator = 1 + v/100
				}
				if modoReferencia && i == 0 {
					fator, v = 1, 0
				}
				acum *= fator
				sigec := math.Round((fator-1)*100*10000) / 10000
				if modoReferencia && i == 0 {
					sigec = 1
				}
				linhas = append(linhas, Linha{MesAno: partes[1] + "/" + partes[2], Percentual: v, FatorMes: fator, FatorAcum: acum, Sigec: sigec})
			}
			if incluiCorrente {
				acumCorrente := 1.01
				if len(linhas) > 0 {
					acumCorrente = linhas[len(linhas)-1].FatorAcum * 1.01
				}
				linhas = append(linhas, Linha{MesAno: fmt.Sprintf("%02d/%d", int(agora.Month()), agora.Year()), Percentual: 1, FatorMes: 1.01, FatorAcum: acumCorrente, Sigec: 1})
			}
			cliques = make([]widget.Clickable, len(linhas))
			selecionada = -1
			if len(linhas) > 0 {
				ult := linhas[len(linhas)-1]
				status = fmt.Sprintf("%d meses. Fator acumulado: %s (%s%%). Último mês: %s, %s%%.",
					len(linhas), br("%.6f", ult.FatorAcum), br("%.2f", (ult.FatorAcum-1)*100), ult.MesAno, br("%.2f", ult.Percentual))
			}
			w.Invalidate()
		}()
	}

	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			if btnMesIni.Clicked(gtx) {
				mesIni = (mesIni + 1) % 12
			}
			if btnMesFim.Clicked(gtx) {
				mesFim = (mesFim + 1) % 12
			}
			if btnModo.Clicked(gtx) {
				modoReferencia = !modoReferencia
			}
			if btnConsultar.Clicked(gtx) {
				consultar()
			}
			if btnColuna.Clicked(gtx) {
				coluna = (coluna + 1) % len(colunas)
			}
			if btnCelula.Clicked(gtx) && selecionada >= 0 && selecionada < len(linhas) {
				texto := celulaTexto(linhas[selecionada])
				if err := copiarWindows(texto); err == nil {
					status = "Célula copiada: " + texto
				}
			}
			if btnLinha.Clicked(gtx) && selecionada >= 0 && selecionada < len(linhas) {
				if err := copiarWindows(linhaTexto(linhas[selecionada])); err == nil {
					status = "Linha copiada: " + linhas[selecionada].MesAno
				}
			}
			if btnTudo.Clicked(gtx) {
				var partes []string
				for _, l := range linhas {
					partes = append(partes, linhaTexto(l))
				}
				if err := copiarWindows(strings.Join(partes, "\r\n")); err == nil {
					status = fmt.Sprintf("%d linhas copiadas.", len(partes))
				}
			}
			for i := range cliques {
				if cliques[i].Clicked(gtx) {
					selecionada = i
				}
			}

			modoTexto := "Mês isolado / período cheio"
			if modoReferencia {
				modoTexto = "Período com mês de referência (fator 1)"
			}
			layout.UniformInset(unit.Dp(20)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(material.H6(tema, "SelicJá 1.6.0 — Selic e índice SIGEC").Layout),
					layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceBetween}.Layout(gtx,
							layout.Rigid(material.Button(tema, &btnMesIni, "Mês inicial: "+meses[mesIni]).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Max.X = gtx.Dp(90)
								return material.Editor(tema, anoIni, "ano").Layout(gtx)
							}),
							layout.Rigid(material.Button(tema, &btnMesFim, "Mês final: "+meses[mesFim]).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Max.X = gtx.Dp(90)
								return material.Editor(tema, anoFim, "ano").Layout(gtx)
							}),
							layout.Rigid(material.Button(tema, &btnModo, modoTexto).Layout),
							layout.Rigid(material.Button(tema, &btnConsultar, "Consultar").Layout),
						)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
					layout.Rigid(material.Body1(tema, status).Layout),
					layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceBetween}.Layout(gtx,
							layout.Rigid(material.Button(tema, &btnColuna, "Coluna: "+colunas[coluna]).Layout),
							layout.Rigid(material.Button(tema, &btnCelula, "Copiar célula").Layout),
							layout.Rigid(material.Button(tema, &btnLinha, "Copiar linha").Layout),
							layout.Rigid(material.Button(tema, &btnTudo, "Copiar tudo").Layout),
						)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
					layout.Rigid(material.Body1(tema, "Mês/Ano\tPercentual\tFator do mês\tFator acumulado\tÍndice SIGEC").Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return material.List(tema, lista).Layout(gtx, len(linhas), func(gtx layout.Context, i int) layout.Dimensions {
							l := linhas[i]
							texto := fmt.Sprintf("%s\t%s%%\t%s\t%s\t%s", l.MesAno, br("%.2f", l.Percentual), br("%.6f", l.FatorMes), br("%.6f", l.FatorAcum), br("%.4f", l.Sigec))
							if i == selecionada {
								texto = "▶ " + texto
							}
							return material.Clickable(gtx, &cliques[i], material.Body1(tema, texto).Layout)
						})
					}),
				)
			})
			e.Frame(gtx.Ops)
		}
	}
}
