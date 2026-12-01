package storage

import (
	"fmt"
	"image/color"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
	"github.com/xuri/excelize/v2"
)

func escapeWifiQR(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`, `:`, `\:`, `"`, `\"`)
	return r.Replace(s)
}

// UpdateLocalSpreadsheet grava automaticamente em .xlsx formatado (padrao) ou .csv se a extensao for .csv.
func UpdateLocalSpreadsheet(filePath string, entry HistoryEntry, formatHint string) error {
	p := strings.TrimSpace(filePath)
	if p == "" {
		return nil
	}
	if strings.EqualFold(filepath.Ext(p), ".csv") {
		return AppendLocalCSV(p, entry)
	}
	if !strings.EqualFold(filepath.Ext(p), ".xlsx") {
		p += ".xlsx"
	}
	return UpdateLocalXLSX(p, entry, formatHint)
}

// UpdateLocalXLSX cria ou atualiza uma planilha Excel (.xlsx) profissional com:
// - Aba "Senha Atual": banner verde, tabela formatada, senha destacada em amarelo e QR Code PNG offline embutido em C3:D7.
// - Aba "Historico": tabela formatada com cabecalho verde e linhas zebradas preservando todas as trocas anteriores.
func UpdateLocalXLSX(xlsxPath string, entry HistoryEntry, formatHint string) error {
	if err := os.MkdirAll(filepath.Dir(xlsxPath), 0o755); err != nil {
		return err
	}

	var f *excelize.File
	var err error
	if _, statErr := os.Stat(xlsxPath); statErr == nil {
		f, err = excelize.OpenFile(xlsxPath)
		if err != nil {
			return fmt.Errorf("erro ao abrir Excel existente %q (verifique se nao esta aberto): %w", xlsxPath, err)
		}
	} else {
		f = excelize.NewFile()
	}
	defer func() { _ = f.Close() }()

	// --- 1. Garantir aba "Historico" preservando dados antigos ---
	const histSheet = "Historico"
	histIdx, _ := f.GetSheetIndex(histSheet)
	isNewHist := histIdx == -1
	if isNewHist {
		if _, err := f.NewSheet(histSheet); err != nil {
			return err
		}
	}

	// --- 2. Recriar aba "Senha Atual" limpa (evita imagens QR empilhadas e garante layout perfeito) ---
	const curSheet = "Senha Atual"
	if idx, _ := f.GetSheetIndex(curSheet); idx != -1 {
		_ = f.DeleteSheet(curSheet)
	}
	curIdx, err := f.NewSheet(curSheet)
	if err != nil {
		return err
	}
	// Remove Sheet1/Planilha1 padrao se existir
	for _, defName := range []string{"Sheet1", "Planilha1"} {
		if idx, _ := f.GetSheetIndex(defName); idx != -1 {
			_ = f.DeleteSheet(defName)
		}
	}
	f.SetActiveSheet(curIdx)

	// --- Estilos ---
	thinBorder := []excelize.Border{
		{Type: "left", Color: "D5DFD9", Style: 1},
		{Type: "right", Color: "D5DFD9", Style: 1},
		{Type: "top", Color: "D5DFD9", Style: 1},
		{Type: "bottom", Color: "D5DFD9", Style: 1},
	}

	bannerStyle, _ := f.NewStyle(&excelize.Style{
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"006B4F"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 13, Color: "FFFFFF", Family: "Calibri"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	labelStyle, _ := f.NewStyle(&excelize.Style{
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"F2F5F3"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 11, Color: "1F2D25", Family: "Calibri"},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", Indent: 1},
		Border:    thinBorder,
	})
	valStyle, _ := f.NewStyle(&excelize.Style{
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"FFFFFF"}, Pattern: 1},
		Font:      &excelize.Font{Size: 11, Color: "1F2D25", Family: "Calibri"},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", Indent: 1},
		Border:    thinBorder,
	})
	ssidStyle, _ := f.NewStyle(&excelize.Style{
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"FFFFFF"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 11, Color: "004D1F", Family: "Calibri"},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", Indent: 1},
		Border:    thinBorder,
	})
	passHighlightStyle, _ := f.NewStyle(&excelize.Style{
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"FFF2CC"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 14, Color: "7F4F00", Family: "Calibri"},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", Indent: 1},
		Border:    thinBorder,
	})
	qrHeaderStyle, _ := f.NewStyle(&excelize.Style{
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"E8F3EE"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 11, Color: "004D1F", Family: "Calibri"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBorder,
	})
	qrBoxStyle, _ := f.NewStyle(&excelize.Style{
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"FFFFFF"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBorder,
	})

	// Larguras e alturas da aba "Senha Atual"
	_ = f.SetColWidth(curSheet, "A", "A", 22)
	_ = f.SetColWidth(curSheet, "B", "B", 30)
	_ = f.SetColWidth(curSheet, "C", "D", 16)

	_ = f.SetRowHeight(curSheet, 1, 30)
	_ = f.SetRowHeight(curSheet, 2, 24)
	_ = f.SetRowHeight(curSheet, 3, 30)
	for r := 4; r <= 7; r++ {
		_ = f.SetRowHeight(curSheet, r, 26)
	}

	// Banner superior A1:D1
	_ = f.MergeCell(curSheet, "A1", "D1")
	_ = f.SetCellValue(curSheet, "A1", "WI-FI CLIENTES — SENHA ATUAL E QR CODE")
	_ = f.SetCellStyle(curSheet, "A1", "D1", bannerStyle)

	if strings.TrimSpace(formatHint) == "" {
		formatHint = "Rotação automática"
	}
	weekLabel := entry.ISOWeek
	if entry.Slot != "" && entry.Slot != entry.ISOWeek {
		weekLabel = fmt.Sprintf("%s (%s)", entry.ISOWeek, entry.Slot)
	}

	rows := []struct {
		row   int
		label string
		val   string
		style int
	}{
		{2, "Rede (SSID)", entry.SSID, ssidStyle},
		{3, "Senha Atual", entry.Password, passHighlightStyle},
		{4, "Última Troca", entry.DateTime, valStyle},
		{5, "Semana / Turno", weekLabel, valStyle},
		{6, "Formato", formatHint, valStyle},
		{7, "Status", "Ativo (ZTE SSID Isolado)", valStyle},
	}
	for _, r := range rows {
		aCell := fmt.Sprintf("A%d", r.row)
		bCell := fmt.Sprintf("B%d", r.row)
		_ = f.SetCellValue(curSheet, aCell, r.label)
		_ = f.SetCellValue(curSheet, bCell, r.val)
		_ = f.SetCellStyle(curSheet, aCell, aCell, labelStyle)
		_ = f.SetCellStyle(curSheet, bCell, bCell, r.style)
	}

	// Painel do QR Code (C2:D7)
	_ = f.MergeCell(curSheet, "C2", "D2")
	_ = f.SetCellValue(curSheet, "C2", "QR Code (aponte a câmera)")
	_ = f.SetCellStyle(curSheet, "C2", "D2", qrHeaderStyle)

	_ = f.MergeCell(curSheet, "C3", "D7")
	_ = f.SetCellStyle(curSheet, "C3", "D7", qrBoxStyle)

	// Gerar QR Code PNG 100% offline e embutir dentro de C3:D7
	wifiPayload := fmt.Sprintf("WIFI:T:WPA;S:%s;P:%s;;", escapeWifiQR(entry.SSID), escapeWifiQR(entry.Password))
	qr, err := qrcode.New(wifiPayload, qrcode.Medium)
	if err == nil {
		qr.BackgroundColor = color.White
		qr.ForegroundColor = color.Black
		if qrBytes, qErr := qr.PNG(240); qErr == nil {
			_ = f.AddPictureFromBytes(curSheet, "C3", &excelize.Picture{
				Extension: ".png",
				File:      qrBytes,
				Format: &excelize.GraphicOptions{
					OffsetX:     34,
					OffsetY:     12,
					ScaleX:      0.66,
					ScaleY:      0.66,
					Positioning: "oneCell",
				},
			})
		}
	}

	// Ocultar linhas de grade na aba "Senha Atual" para ficar limpo igual painel
	showGrid := false
	_ = f.SetSheetView(curSheet, 0, &excelize.ViewOptions{ShowGridLines: &showGrid})

	// --- 3. Estilizar e adicionar linha na aba "Historico" ---
	histHeaderStyle, _ := f.NewStyle(&excelize.Style{
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"006B4F"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 11, Color: "FFFFFF", Family: "Calibri"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBorder,
	})
	histRowEven, _ := f.NewStyle(&excelize.Style{
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"FFFFFF"}, Pattern: 1},
		Font:      &excelize.Font{Size: 10.5, Color: "1F2D25", Family: "Calibri"},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
		Border:    thinBorder,
	})
	histRowOdd, _ := f.NewStyle(&excelize.Style{
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"F4F8F5"}, Pattern: 1},
		Font:      &excelize.Font{Size: 10.5, Color: "1F2D25", Family: "Calibri"},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
		Border:    thinBorder,
	})
	histPassStyle, _ := f.NewStyle(&excelize.Style{
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"FFF8E1"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 10.5, Color: "7F4F00", Family: "Calibri"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBorder,
	})

	existingRows, _ := f.GetRows(histSheet)
	if len(existingRows) == 0 {
		headers := []string{"Data/Hora", "Semana ISO", "Turno / Slot", "Rede (SSID)", "Senha", "Status", "Motivo"}
		for i, h := range headers {
			cell, _ := excelize.CoordinatesToCellName(i+1, 1)
			_ = f.SetCellValue(histSheet, cell, h)
		}
		_ = f.SetCellStyle(histSheet, "A1", "G1", histHeaderStyle)
		_ = f.SetRowHeight(histSheet, 1, 26)
		_ = f.SetColWidth(histSheet, "A", "A", 19)
		_ = f.SetColWidth(histSheet, "B", "B", 13)
		_ = f.SetColWidth(histSheet, "C", "C", 18)
		_ = f.SetColWidth(histSheet, "D", "D", 18)
		_ = f.SetColWidth(histSheet, "E", "E", 15)
		_ = f.SetColWidth(histSheet, "F", "F", 13)
		_ = f.SetColWidth(histSheet, "G", "G", 34)
		_ = f.SetPanes(histSheet, &excelize.Panes{
			Freeze:      true,
			YSplit:      1,
			TopLeftCell: "A2",
			ActivePane:  "bottomLeft",
		})
		existingRows = [][]string{headers}
	}

	nextRow := len(existingRows) + 1
	vals := []string{entry.DateTime, entry.ISOWeek, entry.Slot, entry.SSID, entry.Password, entry.Status, entry.Reason}
	for i, v := range vals {
		cell, _ := excelize.CoordinatesToCellName(i+1, nextRow)
		_ = f.SetCellValue(histSheet, cell, v)
	}
	rowStyle := histRowEven
	if nextRow%2 == 1 {
		rowStyle = histRowOdd
	}
	_ = f.SetCellStyle(histSheet, fmt.Sprintf("A%d", nextRow), fmt.Sprintf("G%d", nextRow), rowStyle)
	_ = f.SetCellStyle(histSheet, fmt.Sprintf("E%d", nextRow), fmt.Sprintf("E%d", nextRow), histPassStyle)
	_ = f.SetRowHeight(histSheet, nextRow, 22)

	if err := f.SaveAs(xlsxPath); err != nil {
		return fmt.Errorf("erro ao salvar Excel %q (feche a planilha se estiver aberta): %w", xlsxPath, err)
	}
	return nil
}
