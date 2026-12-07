package tray

import (
	"fmt"
	"image"
	"image/color"
	stdDraw "image/draw"
	"math"
	"strconv"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	widgetClientWidth  = 340
	widgetClientHeight = 446
)

type WidgetRenderOptions struct {
	Title          string
	SSID           string
	Password       string
	AccentHex      string
	ShowPassword   bool
	CopiedFeedback bool
	Width          int
	Height         int
}

func escapeWifiQR(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`, `:`, `\:`, `"`, `\"`)
	return r.Replace(s)
}

func parseWidgetHex(hexStr string, fallback color.RGBA) color.RGBA {
	s := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(s) != 6 {
		return fallback
	}
	r, e1 := strconv.ParseUint(s[0:2], 16, 8)
	g, e2 := strconv.ParseUint(s[2:4], 16, 8)
	b, e3 := strconv.ParseUint(s[4:6], 16, 8)
	if e1 != nil || e2 != nil || e3 != nil {
		return fallback
	}
	return color.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}
}

func widgetRoundedRect(dst *image.RGBA, x, y, w, h, radius int, col color.RGBA) {
	if radius < 0 {
		radius = 0
	}
	r := float64(radius)
	x0, y0, x1, y1 := x, y, x+w, y+h
	for py := y0; py < y1; py++ {
		if py < dst.Bounds().Min.Y || py >= dst.Bounds().Max.Y {
			continue
		}
		for px := x0; px < x1; px++ {
			if px < dst.Bounds().Min.X || px >= dst.Bounds().Max.X {
				continue
			}
			var cx, cy float64
			inCorner := false
			fx, fy := float64(px)+0.5, float64(py)+0.5
			if fx < float64(x0)+r && fy < float64(y0)+r {
				cx, cy, inCorner = float64(x0)+r, float64(y0)+r, true
			} else if fx > float64(x1)-r && fy < float64(y0)+r {
				cx, cy, inCorner = float64(x1)-r, float64(y0)+r, true
			} else if fx < float64(x0)+r && fy > float64(y1)-r {
				cx, cy, inCorner = float64(x0)+r, float64(y1)-r, true
			} else if fx > float64(x1)-r && fy > float64(y1)-r {
				cx, cy, inCorner = float64(x1)-r, float64(y1)-r, true
			}
			cov := 1.0
			if inCorner {
				dist := math.Hypot(fx-cx, fy-cy)
				if dist >= r+0.5 {
					continue
				}
				if dist > r-0.5 {
					cov = r + 0.5 - dist
				}
			}
			a := (float64(col.A) / 255.0) * cov
			if a <= 0 {
				continue
			}
			off := dst.PixOffset(px, py)
			if a >= 0.999 {
				dst.Pix[off+0] = col.R
				dst.Pix[off+1] = col.G
				dst.Pix[off+2] = col.B
				dst.Pix[off+3] = 255
			} else {
				inv := 1.0 - a
				dst.Pix[off+0] = uint8(float64(col.R)*a + float64(dst.Pix[off+0])*inv)
				dst.Pix[off+1] = uint8(float64(col.G)*a + float64(dst.Pix[off+1])*inv)
				dst.Pix[off+2] = uint8(float64(col.B)*a + float64(dst.Pix[off+2])*inv)
				dst.Pix[off+3] = 255
			}
		}
	}
}

func widgetCenteredText(dst *image.RGBA, text string, face font.Face, col color.RGBA, centerX, baselineY int) {
	if face == nil || text == "" {
		return
	}
	d := &font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(col),
		Face: face,
	}
	adv := d.MeasureString(text).Round()
	d.Dot = fixed.Point26_6{
		X: fixed.I(centerX - adv/2),
		Y: fixed.I(baselineY),
	}
	d.DrawString(text)
}

func loadWidgetFace(ttfBytes []byte, sizePt float64) (font.Face, error) {
	f, err := opentype.Parse(ttfBytes)
	if err != nil {
		return nil, err
	}
	return opentype.NewFace(f, &opentype.FaceOptions{
		Size:    sizePt,
		DPI:     72,
		Hinting: font.HintingFull,
	})
}

// RenderWidgetImage renderiza o card limpo do Widget QR Code (Rede, QR Code e Senha).
// Retorna a imagem RGBA e o retangulo clicavel da senha (para copiar em 1 clique).
func RenderWidgetImage(opts WidgetRenderOptions) (*image.RGBA, image.Rectangle, error) {
	w := opts.Width
	h := opts.Height
	if w <= 0 {
		w = widgetClientWidth
	}
	if h <= 0 {
		h = widgetClientHeight
	}

	title := strings.TrimSpace(opts.Title)
	if title == "" {
		title = "Wi-Fi Clientes"
	}
	ssid := strings.TrimSpace(opts.SSID)
	if ssid == "" {
		ssid = "(rede nao configurada)"
	}
	pass := strings.TrimSpace(opts.Password)

	headerGreen := color.RGBA{0, 77, 31, 255}
	accent := parseWidgetHex(opts.AccentHex, color.RGBA{166, 206, 57, 255})
	cardBg := color.RGBA{247, 250, 248, 255}
	borderCol := color.RGBA{214, 226, 219, 255}
	textDark := color.RGBA{22, 34, 28, 255}
	textMuted := color.RGBA{104, 120, 111, 255}

	canvas := image.NewRGBA(image.Rect(0, 0, w, h))
	stdDraw.Draw(canvas, canvas.Bounds(), &image.Uniform{cardBg}, image.Point{}, stdDraw.Src)

	// Cabecalho verde esmeralda + faixa accent
	headerH := 56
	stdDraw.Draw(canvas, image.Rect(0, 0, w, headerH), &image.Uniform{headerGreen}, image.Point{}, stdDraw.Src)
	stdDraw.Draw(canvas, image.Rect(0, headerH, w, headerH+5), &image.Uniform{accent}, image.Point{}, stdDraw.Src)

	titleFace, _ := loadWidgetFace(gobold.TTF, 19)
	ssidSize := 15.5
	if len(ssid) > 22 {
		ssidSize = 13.5
	}
	ssidFace, _ := loadWidgetFace(gobold.TTF, ssidSize)
	passFace, _ := loadWidgetFace(gobold.TTF, 17.5)
	hintFace, _ := loadWidgetFace(goregular.TTF, 11.0)
	defer func() {
		for _, f := range []font.Face{titleFace, ssidFace, passFace, hintFace} {
			if f != nil {
				_ = f.Close()
			}
		}
	}()

	cx := w / 2
	widgetCenteredText(canvas, title, titleFace, color.RGBA{255, 255, 255, 255}, cx, 35)

	// Moldura do QR Code centralizado
	qrBoxSize := 242
	qrBoxX := (w - qrBoxSize) / 2
	qrBoxY := headerH + 22
	widgetRoundedRect(canvas, qrBoxX-1, qrBoxY-1, qrBoxSize+2, qrBoxSize+2, 16, borderCol)
	widgetRoundedRect(canvas, qrBoxX, qrBoxY, qrBoxSize, qrBoxSize, 15, color.RGBA{255, 255, 255, 255})

	wifiPayload := fmt.Sprintf("WIFI:T:WPA;S:%s;P:%s;;", escapeWifiQR(ssid), escapeWifiQR(pass))
	qr, err := qrcode.New(wifiPayload, qrcode.Medium)
	if err != nil {
		return nil, image.Rectangle{}, fmt.Errorf("falha ao gerar QR do widget: %w", err)
	}
	qr.BackgroundColor = color.White
	qr.ForegroundColor = color.Black
	qrImg := qr.Image(224)

	qrPad := 9
	qrDst := image.Rect(qrBoxX+qrPad, qrBoxY+qrPad, qrBoxX+qrBoxSize-qrPad, qrBoxY+qrBoxSize-qrPad)
	xdraw.NearestNeighbor.Scale(canvas, qrDst, qrImg, qrImg.Bounds(), stdDraw.Over, nil)

	// Nome da rede (SSID)
	ssidY := qrBoxY + qrBoxSize + 28
	widgetCenteredText(canvas, "Rede: "+ssid, ssidFace, headerGreen, cx, ssidY)

	// Pilula clicavel com a senha atual (clique copia para o Ctrl+V)
	pillW := w - 44
	pillH := 42
	pillX := (w - pillW) / 2
	pillY := ssidY + 14
	passRect := image.Rect(pillX, pillY, pillX+pillW, pillY+pillH)

	if opts.ShowPassword && pass != "" {
		if opts.CopiedFeedback {
			widgetRoundedRect(canvas, pillX, pillY, pillW, pillH, 11, color.RGBA{16, 185, 129, 255})
			widgetCenteredText(canvas, "Senha copiada! (Ctrl+V)", passFace, color.RGBA{255, 255, 255, 255}, cx, pillY+27)
		} else {
			widgetRoundedRect(canvas, pillX-1, pillY-1, pillW+2, pillH+2, 12, color.RGBA{182, 214, 194, 255})
			widgetRoundedRect(canvas, pillX, pillY, pillW, pillH, 11, color.RGBA{234, 245, 238, 255})
			widgetCenteredText(canvas, "Senha: "+pass, passFace, textDark, cx, pillY+27)
		}
	} else if !opts.ShowPassword {
		passRect = image.Rectangle{}
		widgetCenteredText(canvas, "Aponte a câmera do celular para conectar", hintFace, textMuted, cx, pillY+24)
	} else {
		passRect = image.Rectangle{}
		widgetRoundedRect(canvas, pillX, pillY, pillW, pillH, 11, color.RGBA{237, 241, 238, 255})
		widgetCenteredText(canvas, "Sem senha gerada ainda", hintFace, textMuted, cx, pillY+25)
	}

	// Rodape discreto
	footerText := "Clique na senha para copiar • Clique fora para voltar ao PDV"
	if passRect.Empty() {
		footerText = "Clique fora ou pressione Esc para voltar ao PDV"
	}
	widgetCenteredText(canvas, footerText, hintFace, textMuted, cx, h-14)

	return canvas, passRect, nil
}

// rgbaToBGRA converte image.RGBA para buffer BGRA top-down pronto para Win32 StretchDIBits.
func rgbaToBGRA(img *image.RGBA) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	out := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		srcOff := y * img.Stride
		dstOff := y * w * 4
		for x := 0; x < w; x++ {
			out[dstOff+x*4+0] = img.Pix[srcOff+x*4+2] // B
			out[dstOff+x*4+1] = img.Pix[srcOff+x*4+1] // G
			out[dstOff+x*4+2] = img.Pix[srcOff+x*4+0] // R
			out[dstOff+x*4+3] = img.Pix[srcOff+x*4+3] // A
		}
	}
	return out
}
