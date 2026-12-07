package tray

import (
	"fmt"
	"image"
	"image/color"
	stdDraw "image/draw"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"

	qrcode "github.com/skip2/go-qrcode"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	widgetLogicalWidth  = 360
	widgetLogicalHeight = 486
)

type WidgetRenderOptions struct {
	Title          string
	SSID           string
	Password       string
	AccentHex      string
	ShowPassword   bool
	PassHovered    bool
	CopiedFeedback bool
	Scale          float64 // escala DPI real do monitor (1.0 = 96 DPI, 1.25 = 120 DPI, 1.5 = 144 DPI...)
}

var (
	widgetFontsOnce   sync.Once
	widgetBoldFont    *opentype.Font
	widgetSemiFont    *opentype.Font
	widgetRegularFont *opentype.Font
)

func loadFontWithFallback(winPaths []string, fallbackTTF []byte) *opentype.Font {
	for _, p := range winPaths {
		if b, err := os.ReadFile(p); err == nil {
			if f, err := opentype.Parse(b); err == nil {
				return f
			}
		}
	}
	f, _ := opentype.Parse(fallbackTTF)
	return f
}

func initWidgetFonts() {
	widgetFontsOnce.Do(func() {
		winDir := os.Getenv("WINDIR")
		if winDir == "" {
			winDir = `C:\Windows`
		}
		fontsDir := winDir + `\Fonts\`
		widgetBoldFont = loadFontWithFallback([]string{fontsDir + "segoeuib.ttf", fontsDir + "arialbd.ttf"}, gobold.TTF)
		widgetSemiFont = loadFontWithFallback([]string{fontsDir + "seguisb.ttf", fontsDir + "segoeuib.ttf"}, gobold.TTF)
		widgetRegularFont = loadFontWithFallback([]string{fontsDir + "segoeui.ttf", fontsDir + "arial.ttf"}, goregular.TTF)
	})
}

func newWidgetFace(f *opentype.Font, sizePt, dpi float64) font.Face {
	if f == nil {
		return nil
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{
		Size:    sizePt,
		DPI:     dpi,
		Hinting: font.HintingNone, // HintingNone + 2x supersampling produz curvas suaves sem serrilhado
	})
	if err != nil {
		return nil
	}
	return face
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

func blendPixel(dst *image.RGBA, px, py int, col color.RGBA, alpha float64) {
	if alpha <= 0 {
		return
	}
	off := dst.PixOffset(px, py)
	if alpha >= 0.999 {
		dst.Pix[off+0] = col.R
		dst.Pix[off+1] = col.G
		dst.Pix[off+2] = col.B
		dst.Pix[off+3] = 255
		return
	}
	inv := 1.0 - alpha
	dst.Pix[off+0] = uint8(float64(col.R)*alpha + float64(dst.Pix[off+0])*inv)
	dst.Pix[off+1] = uint8(float64(col.G)*alpha + float64(dst.Pix[off+1])*inv)
	dst.Pix[off+2] = uint8(float64(col.B)*alpha + float64(dst.Pix[off+2])*inv)
	dst.Pix[off+3] = 255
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
			blendPixel(dst, px, py, col, (float64(col.A)/255.0)*cov)
		}
	}
}

func widgetGradientHeader(dst *image.RGBA, w, h int, topLeft, bottomRight color.RGBA) {
	fw, fh := float64(w), float64(h)
	for py := 0; py < h && py < dst.Bounds().Max.Y; py++ {
		for px := 0; px < w && px < dst.Bounds().Max.X; px++ {
			t := (float64(px)/fw)*0.35 + (float64(py)/fh)*0.65
			if t > 1 {
				t = 1
			}
			off := dst.PixOffset(px, py)
			dst.Pix[off+0] = uint8(float64(topLeft.R)*(1-t) + float64(bottomRight.R)*t)
			dst.Pix[off+1] = uint8(float64(topLeft.G)*(1-t) + float64(bottomRight.G)*t)
			dst.Pix[off+2] = uint8(float64(topLeft.B)*(1-t) + float64(bottomRight.B)*t)
			dst.Pix[off+3] = 255
		}
	}
}

func widgetSoftShadow(dst *image.RGBA, x, y, w, h, radius, spread int) {
	for s := spread; s >= 1; s-- {
		alpha := uint8(math.Round(10.0 * (1.0 - float64(s-1)/float64(spread))))
		if alpha == 0 {
			continue
		}
		widgetRoundedRect(dst, x-s/2, y+s, w+s, h+s/2, radius+s/2, color.RGBA{0, 32, 16, alpha})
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

// drawPixelPerfectQR desenha a matriz do QR Code diretamente em pixels fisicos
// usando largura inteira exata por modulo (zero borrão ou distorcao de escala).
func drawPixelPerfectQR(dst *image.RGBA, qr *qrcode.QRCode, box image.Rectangle) {
	bitmap := qr.Bitmap()
	n := len(bitmap)
	if n == 0 {
		return
	}
	availW := box.Dx()
	availH := box.Dy()
	avail := availW
	if availH < avail {
		avail = availH
	}
	modPx := avail / n
	if modPx < 2 {
		modPx = 2
	}
	total := modPx * n
	startX := box.Min.X + (availW-total)/2
	startY := box.Min.Y + (availH-total)/2

	black := color.RGBA{12, 24, 18, 255}
	for row := 0; row < n; row++ {
		for col := 0; col < n; col++ {
			if !bitmap[row][col] {
				continue
			}
			x0 := startX + col*modPx
			y0 := startY + row*modPx
			for dy := 0; dy < modPx; dy++ {
				py := y0 + dy
				if py < dst.Bounds().Min.Y || py >= dst.Bounds().Max.Y {
					continue
				}
				for dx := 0; dx < modPx; dx++ {
					px := x0 + dx
					if px < dst.Bounds().Min.X || px >= dst.Bounds().Max.X {
						continue
					}
					off := dst.PixOffset(px, py)
					dst.Pix[off+0] = black.R
					dst.Pix[off+1] = black.G
					dst.Pix[off+2] = black.B
					dst.Pix[off+3] = 255
				}
			}
		}
	}
}

// RenderWidgetImage renderiza o Widget QR Code em altissima definicao:
// - Cartao, sombras, gradientes e tipografia Segoe UI renderizados com supersampling 2x (CatmullRom)
// - QR Code desenhado por matriz com modulos inteiros 1:1 diretamente nos pixels fisicos finais
func RenderWidgetImage(opts WidgetRenderOptions) (*image.RGBA, image.Rectangle, error) {
	initWidgetFonts()

	scale := opts.Scale
	if scale < 0.75 || scale > 4.0 {
		scale = 1.0
	}

	outW := int(math.Round(float64(widgetLogicalWidth) * scale))
	outH := int(math.Round(float64(widgetLogicalHeight) * scale))

	// Supersampling 2x para textos Segoe UI e cantos arredondados cristalinos
	const ss = 2.0
	ssScale := scale * ss
	hiW := int(math.Round(float64(outW) * ss))
	hiH := int(math.Round(float64(outH) * ss))
	sc := func(v float64) int { return int(math.Round(v * ssScale)) }
	pxOut := func(v float64) int { return int(math.Round(v * scale)) }

	title := strings.TrimSpace(opts.Title)
	if title == "" {
		title = "Wi-Fi Clientes"
	}
	ssid := strings.TrimSpace(opts.SSID)
	if ssid == "" {
		ssid = "(rede nao configurada)"
	}
	pass := strings.TrimSpace(opts.Password)

	accent := parseWidgetHex(opts.AccentHex, color.RGBA{166, 206, 57, 255})
	headerTop := color.RGBA{6, 108, 52, 255}
	headerBot := color.RGBA{0, 77, 31, 255}
	cardBg := color.RGBA{244, 248, 246, 255}
	borderCol := color.RGBA{214, 228, 220, 255}
	textDark := color.RGBA{18, 32, 25, 255}
	textMuted := color.RGBA{96, 114, 104, 255}

	hi := image.NewRGBA(image.Rect(0, 0, hiW, hiH))
	stdDraw.Draw(hi, hi.Bounds(), &image.Uniform{cardBg}, image.Point{}, stdDraw.Src)

	// Cabecalho com gradiente esmeralda + faixa accent
	headerH := sc(62)
	accentH := sc(5)
	widgetGradientHeader(hi, hiW, headerH, headerTop, headerBot)
	stdDraw.Draw(hi, image.Rect(0, headerH, hiW, headerH+accentH), &image.Uniform{accent}, image.Point{}, stdDraw.Src)

	// Fontes Segoe UI em 96 DPI * ssScale (tipografia nativa nitida)
	dpi := 96.0 * ssScale
	titleFace := newWidgetFace(widgetBoldFont, 15.5, dpi)
	microFace := newWidgetFace(widgetSemiFont, 8.2, dpi)
	ssidPt := 13.5
	if len(ssid) > 20 {
		ssidPt = 11.8
	}
	if len(ssid) > 27 {
		ssidPt = 10.5
	}
	ssidFace := newWidgetFace(widgetBoldFont, ssidPt, dpi)
	passFace := newWidgetFace(widgetBoldFont, 15.0, dpi)
	hintFace := newWidgetFace(widgetRegularFont, 8.8, dpi)
	defer func() {
		for _, f := range []font.Face{titleFace, microFace, ssidFace, passFace, hintFace} {
			if f != nil {
				_ = f.Close()
			}
		}
	}()

	cx := hiW / 2
	widgetCenteredText(hi, title, titleFace, color.RGBA{255, 255, 255, 255}, cx, sc(39))

	// Moldura branca elevada do QR Code com sombra suave
	qrBoxLog := 258.0
	qrBoxXLog := (float64(widgetLogicalWidth) - qrBoxLog) / 2.0
	qrBoxYLog := 84.0
	qrBoxX, qrBoxY, qrBoxSz := sc(qrBoxXLog), sc(qrBoxYLog), sc(qrBoxLog)

	widgetSoftShadow(hi, qrBoxX, qrBoxY, qrBoxSz, qrBoxSz, sc(18), sc(10))
	widgetRoundedRect(hi, qrBoxX-sc(1), qrBoxY-sc(1), qrBoxSz+sc(2), qrBoxSz+sc(2), sc(19), borderCol)
	widgetRoundedRect(hi, qrBoxX, qrBoxY, qrBoxSz, qrBoxSz, sc(18), color.RGBA{255, 255, 255, 255})

	// Secao Nome da Rede (SSID)
	ssidBlockY := qrBoxYLog + qrBoxLog + 24.0
	widgetCenteredText(hi, "REDE WI-FI", microFace, textMuted, cx, sc(ssidBlockY))
	widgetCenteredText(hi, ssid, ssidFace, headerBot, cx, sc(ssidBlockY+22.0))

	// Pilula interativa da senha (clique copia para o Ctrl+V)
	pillWLog := float64(widgetLogicalWidth) - 44.0
	pillHLog := 46.0
	pillXLog := (float64(widgetLogicalWidth) - pillWLog) / 2.0
	pillYLog := ssidBlockY + 34.0

	pillX, pillY, pillW, pillH := sc(pillXLog), sc(pillYLog), sc(pillWLog), sc(pillHLog)
	passRectOut := image.Rect(pxOut(pillXLog), pxOut(pillYLog), pxOut(pillXLog+pillWLog), pxOut(pillYLog+pillHLog))

	if opts.ShowPassword && pass != "" {
		if opts.CopiedFeedback {
			widgetRoundedRect(hi, pillX, pillY, pillW, pillH, sc(13), color.RGBA{16, 185, 129, 255})
			widgetCenteredText(hi, "Senha copiada! (Ctrl+V)", passFace, color.RGBA{255, 255, 255, 255}, cx, sc(pillYLog+30.0))
		} else {
			pillBorder := color.RGBA{182, 214, 195, 255}
			pillFill := color.RGBA{234, 245, 239, 255}
			if opts.PassHovered {
				pillBorder = color.RGBA{16, 185, 129, 255}
				pillFill = color.RGBA{222, 243, 232, 255}
			}
			widgetRoundedRect(hi, pillX-sc(1.5), pillY-sc(1.5), pillW+sc(3), pillH+sc(3), sc(14), pillBorder)
			widgetRoundedRect(hi, pillX, pillY, pillW, pillH, sc(13), pillFill)
			widgetCenteredText(hi, "Senha: "+pass, passFace, textDark, cx, sc(pillYLog+30.0))
		}
	} else if !opts.ShowPassword {
		passRectOut = image.Rectangle{}
		widgetCenteredText(hi, "Aponte a câmera do celular para conectar", hintFace, textMuted, cx, sc(pillYLog+26.0))
	} else {
		passRectOut = image.Rectangle{}
		widgetRoundedRect(hi, pillX, pillY, pillW, pillH, sc(13), color.RGBA{234, 239, 236, 255})
		widgetCenteredText(hi, "Sem senha gerada ainda", hintFace, textMuted, cx, sc(pillYLog+27.0))
	}

	// Rodape discreto e legivel
	footerText := "Clique na senha para copiar  •  Clique fora para voltar ao PDV"
	if passRectOut.Empty() {
		footerText = "Clique fora ou pressione Esc para voltar ao PDV"
	}
	widgetCenteredText(hi, footerText, hintFace, textMuted, cx, sc(float64(widgetLogicalHeight)-14.0))

	// Downsample 2x -> 1x com CatmullRom (anti-aliasing suave de altissima qualidade)
	finalImg := image.NewRGBA(image.Rect(0, 0, outW, outH))
	xdraw.CatmullRom.Scale(finalImg, finalImg.Bounds(), hi, hi.Bounds(), stdDraw.Src, nil)

	// Agora desenha o QR Code 1:1 diretamente nos pixels fisicos finais (nitidez absoluta!)
	wifiPayload := fmt.Sprintf("WIFI:T:WPA;S:%s;P:%s;;", escapeWifiQR(ssid), escapeWifiQR(pass))
	qr, err := qrcode.New(wifiPayload, qrcode.Medium)
	if err != nil {
		return nil, image.Rectangle{}, fmt.Errorf("falha ao gerar QR do widget: %w", err)
	}
	qrPadLog := 10.0
	qrOutBox := image.Rect(
		pxOut(qrBoxXLog+qrPadLog),
		pxOut(qrBoxYLog+qrPadLog),
		pxOut(qrBoxXLog+qrBoxLog-qrPadLog),
		pxOut(qrBoxYLog+qrBoxLog-qrPadLog),
	)
	drawPixelPerfectQR(finalImg, qr, qrOutBox)

	return finalImg, passRectOut, nil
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
