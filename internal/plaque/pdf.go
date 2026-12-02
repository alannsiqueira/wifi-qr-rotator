package plaque

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-pdf/fpdf"
	qrcode "github.com/skip2/go-qrcode"
)

type Options struct {
	BaseLogoPath string
	SSID         string
	Password     string
	CardTitle    string
	CardSubtitle string
	ShowPassword bool
	AccentHex    string
}

func escapeWifi(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`, `:`, `\:`, `"`, `\"`)
	return r.Replace(s)
}

func parseRGB(hexStr string, defR, defG, defB int) (int, int, int) {
	s := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(s) != 6 {
		return defR, defG, defB
	}
	r, e1 := strconv.ParseInt(s[0:2], 16, 32)
	g, e2 := strconv.ParseInt(s[2:4], 16, 32)
	b, e3 := strconv.ParseInt(s[4:6], 16, 32)
	if e1 != nil || e2 != nil || e3 != nil {
		return defR, defG, defB
	}
	return int(r), int(g), int(b)
}

// GenerateA4PDFBytes gera uma placa A4 (210x297 mm) pronta para impressao no balcao com logo + QR Code offline.
func GenerateA4PDFBytes(opts Options) ([]byte, error) {
	ssid := strings.TrimSpace(opts.SSID)
	if ssid == "" {
		ssid = "Wi-Fi Clientes"
	}
	title := strings.TrimSpace(opts.CardTitle)
	if title == "" {
		title = "Wi-Fi Clientes"
	}
	subtitle := strings.TrimSpace(opts.CardSubtitle)
	if subtitle == "" {
		subtitle = "Aponte a câmera do celular para conectar automaticamente"
	}

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 15, 15)
	pdf.SetAutoPageBreak(false, 0)
	pdf.AddPage()
	tr := pdf.UnicodeTranslatorFromDescriptor("")

	// Cores da marca (amostradas do logo se existir, fallback verde Cia da Saude)
	bgR, bgG, bgB := 0, 77, 31
	acR, acG, acB := parseRGB(opts.AccentHex, 166, 206, 57)

	var logoPNG []byte
	var logoW, logoH float64
	if opts.BaseLogoPath != "" {
		if f, err := os.Open(opts.BaseLogoPath); err == nil {
			if img, _, decErr := image.Decode(f); decErr == nil {
				b := img.Bounds()
				c := img.At(b.Min.X+5, b.Min.Y+5)
				r16, g16, b16, _ := c.RGBA()
				rr, gg, bb := int(r16>>8), int(g16>>8), int(b16>>8)
				luma := 0.299*float64(rr) + 0.587*float64(gg) + 0.114*float64(bb)
				if luma < 160 {
					bgR, bgG, bgB = rr, gg, bb
				}
				var buf bytes.Buffer
				if png.Encode(&buf, img) == nil {
					logoPNG = buf.Bytes()
					logoW = float64(b.Dx())
					logoH = float64(b.Dy())
				}
			}
			f.Close()
		}
	}

	// Cabecalho colorido superior (210 x 62 mm)
	pdf.SetFillColor(bgR, bgG, bgB)
	pdf.Rect(0, 0, 210, 62, "F")
	// Faixa accent na base do cabecalho
	pdf.SetFillColor(acR, acG, acB)
	pdf.Rect(0, 62, 210, 4, "F")

	if len(logoPNG) > 0 && logoW > 0 && logoH > 0 {
		opt := fpdf.ImageOptions{ImageType: "PNG", ReadDpi: true}
		pdf.RegisterImageOptionsReader("store_logo", opt, bytes.NewReader(logoPNG))
		maxW, maxH := 140.0, 50.0
		ratio := logoW / logoH
		dw := maxW
		dh := dw / ratio
		if dh > maxH {
			dh = maxH
			dw = dh * ratio
		}
		pdf.ImageOptions("store_logo", (210-dw)/2, (62-dh)/2, dw, dh, false, opt, 0, "")
	} else {
		pdf.SetTextColor(255, 255, 255)
		pdf.SetFont("Helvetica", "B", 28)
		pdf.SetXY(15, 22)
		pdf.CellFormat(180, 18, tr(title), "", 0, "C", false, 0, "")
	}

	// Titulo principal
	pdf.SetTextColor(bgR, bgG, bgB)
	pdf.SetFont("Helvetica", "B", 28)
	pdf.SetXY(15, 76)
	pdf.CellFormat(180, 14, tr(title), "", 0, "C", false, 0, "")

	pdf.SetTextColor(80, 95, 85)
	pdf.SetFont("Helvetica", "", 13)
	pdf.SetXY(15, 92)
	pdf.CellFormat(180, 8, tr(subtitle), "", 0, "C", false, 0, "")

	// Moldura do QR Code (centro da pagina)
	qrBoxSize := 116.0
	qrBoxX := (210 - qrBoxSize) / 2
	qrBoxY := 106.0
	pdf.SetDrawColor(210, 222, 215)
	pdf.SetLineWidth(0.8)
	pdf.SetFillColor(255, 255, 255)
	pdf.RoundedRect(qrBoxX, qrBoxY, qrBoxSize, qrBoxSize, 6, "1234", "FD")

	wifiPayload := fmt.Sprintf("WIFI:T:WPA;S:%s;P:%s;;", escapeWifi(ssid), escapeWifi(opts.Password))
	qr, err := qrcode.New(wifiPayload, qrcode.Medium)
	if err != nil {
		return nil, fmt.Errorf("falha ao gerar QR para PDF: %w", err)
	}
	qr.BackgroundColor = color.White
	qr.ForegroundColor = color.Black
	qrPNG, err := qr.PNG(600)
	if err != nil {
		return nil, err
	}
	qrOpt := fpdf.ImageOptions{ImageType: "PNG", ReadDpi: true}
	pdf.RegisterImageOptionsReader("wifi_qr", qrOpt, bytes.NewReader(qrPNG))
	qrPad := 6.0
	pdf.ImageOptions("wifi_qr", qrBoxX+qrPad, qrBoxY+qrPad, qrBoxSize-2*qrPad, qrBoxSize-2*qrPad, false, qrOpt, 0, "")

	// Caixa de credenciais (Rede e Senha)
	infoY := qrBoxY + qrBoxSize + 12
	infoH := 36.0
	if !opts.ShowPassword {
		infoH = 22.0
	}
	pdf.SetFillColor(242, 246, 243)
	pdf.SetDrawColor(210, 222, 215)
	pdf.RoundedRect(25, infoY, 160, infoH, 5, "1234", "FD")

	pdf.SetTextColor(bgR, bgG, bgB)
	pdf.SetFont("Helvetica", "B", 18)
	pdf.SetXY(25, infoY+5)
	pdf.CellFormat(160, 12, tr("Rede: "+ssid), "", 0, "C", false, 0, "")

	if opts.ShowPassword && strings.TrimSpace(opts.Password) != "" {
		pdf.SetTextColor(127, 79, 0)
		pdf.SetFont("Helvetica", "B", 20)
		pdf.SetXY(25, infoY+19)
		pdf.CellFormat(160, 12, tr("Senha: "+opts.Password), "", 0, "C", false, 0, "")
	}

	// Rodape discreto
	pdf.SetTextColor(130, 145, 136)
	pdf.SetFont("Helvetica", "", 10)
	pdf.SetXY(15, 280)
	pdf.CellFormat(180, 8, tr("Gerado automaticamente pelo Wi-Fi QR Rotator"), "", 0, "C", false, 0, "")

	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func GenerateA4PDFFile(opts Options, outPath string) error {
	b, err := GenerateA4PDFBytes(opts)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(outPath, b, 0o644)
}
