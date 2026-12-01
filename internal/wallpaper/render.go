package wallpaper

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	stdDraw "image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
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

type RenderOptions struct {
	BaseLogoPath string
	SSID         string
	Password     string
	CardTitle    string
	CardSubtitle string
	Position     string // bottom-right | bottom-left | top-right | top-left
	ShowPassword bool
	AccentHex    string
	Width        int // se <= 0, detecta automaticamente a resolucao do monitor
	Height       int
}

func escapeWifiField(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`, `:`, `\:`, `"`, `\"`)
	return r.Replace(s)
}

func parseHexColor(hexStr string, fallback color.RGBA) color.RGBA {
	s := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(s) != 6 {
		return fallback
	}
	r, err1 := strconv.ParseUint(s[0:2], 16, 8)
	g, err2 := strconv.ParseUint(s[2:4], 16, 8)
	b, err3 := strconv.ParseUint(s[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return fallback
	}
	return color.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}
}

func colorToRGBA(c color.Color) color.RGBA {
	r, g, b, a := c.RGBA()
	return color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: uint8(a >> 8)}
}

// fillRoundedRect preenche um retangulo arredondado com alpha blending suave.
func fillRoundedRect(dst *image.RGBA, x, y, w, h, radius int, col color.RGBA) {
	if radius < 0 {
		radius = 0
	}
	r := float64(radius)
	x0, y0 := x, y
	x1, y1 := x+w, y+h

	for py := y0; py < y1; py++ {
		if py < dst.Bounds().Min.Y || py >= dst.Bounds().Max.Y {
			continue
		}
		for px := x0; px < x1; px++ {
			if px < dst.Bounds().Min.X || px >= dst.Bounds().Max.X {
				continue
			}
			// Distancia ate os 4 cantos arredondados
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
					cov = (r + 0.5) - dist
				}
			}

			alpha := (float64(col.A) / 255.0) * cov
			if alpha <= 0 {
				continue
			}
			orig := dst.RGBAAt(px, py)
			inv := 1.0 - alpha
			dst.SetRGBA(px, py, color.RGBA{
				R: uint8(math.Round(float64(col.R)*alpha + float64(orig.R)*inv)),
				G: uint8(math.Round(float64(col.G)*alpha + float64(orig.G)*inv)),
				B: uint8(math.Round(float64(col.B)*alpha + float64(orig.B)*inv)),
				A: 255,
			})
		}
	}
}

func fillTopAccentBar(dst *image.RGBA, x, y, w, barH, radius int, col color.RGBA) {
	r := float64(radius)
	x0, y0 := x, y
	x1, y1 := x+w, y+barH
	for py := y0; py < y1; py++ {
		if py < dst.Bounds().Min.Y || py >= dst.Bounds().Max.Y {
			continue
		}
		for px := x0; px < x1; px++ {
			if px < dst.Bounds().Min.X || px >= dst.Bounds().Max.X {
				continue
			}
			fx, fy := float64(px)+0.5, float64(py)+0.5
			if fx < float64(x0)+r && fy < float64(y0)+r {
				if math.Hypot(fx-(float64(x0)+r), fy-(float64(y0)+r)) > r {
					continue
				}
			} else if fx > float64(x1)-r && fy < float64(y0)+r {
				if math.Hypot(fx-(float64(x1)-r), fy-(float64(y0)+r)) > r {
					continue
				}
			}
			dst.SetRGBA(px, py, col)
		}
	}
}

func loadFontFace(ttfBytes []byte, sizePt float64) (font.Face, error) {
	tt, err := opentype.Parse(ttfBytes)
	if err != nil {
		return nil, err
	}
	return opentype.NewFace(tt, &opentype.FaceOptions{
		Size:    sizePt,
		DPI:     96,
		Hinting: font.HintingFull,
	})
}

func drawCenteredText(dst *image.RGBA, text string, face font.Face, col color.Color, centerX, baselineY int) {
	d := &font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(col),
		Face: face,
	}
	adv := d.MeasureString(text)
	d.Dot = fixed.Point26_6{
		X: fixed.I(centerX) - adv/2,
		Y: fixed.I(baselineY),
	}
	d.DrawString(text)
}

func RenderImage(opts RenderOptions) (*image.RGBA, error) {
	w, h := opts.Width, opts.Height
	if w <= 0 || h <= 0 {
		w, h = GetScreenResolution()
	}
	if w < 800 || h < 600 {
		w, h = 1366, 768
	}

	// 1. Carregar imagem base (sem nunca modificar o arquivo original)
	bgColor := color.RGBA{R: 0, G: 77, B: 31, A: 255}
	var baseImg image.Image
	if opts.BaseLogoPath != "" {
		f, err := os.Open(opts.BaseLogoPath)
		if err != nil {
			return nil, fmt.Errorf("nao foi possivel abrir imagem base %q: %w", opts.BaseLogoPath, err)
		}
		img, _, decErr := image.Decode(f)
		f.Close()
		if decErr != nil {
			return nil, fmt.Errorf("formato de imagem base invalido (%q): %w", opts.BaseLogoPath, decErr)
		}
		baseImg = img
		b := baseImg.Bounds()
		sx := b.Min.X + 8
		sy := b.Min.Y + 8
		if sx >= b.Max.X {
			sx = b.Min.X
		}
		if sy >= b.Max.Y {
			sy = b.Min.Y
		}
		bgColor = colorToRGBA(baseImg.At(sx, sy))
	}

	canvas := image.NewRGBA(image.Rect(0, 0, w, h))
	stdDraw.Draw(canvas, canvas.Bounds(), image.NewUniform(bgColor), image.Point{}, stdDraw.Src)

	// 2. Desenhar o logo original mantendo proporcao exata
	if baseImg != nil {
		bw := float64(baseImg.Bounds().Dx())
		bh := float64(baseImg.Bounds().Dy())
		scale := math.Min(float64(w)/bw, float64(h)/bh)
		dw := int(math.Round(bw * scale))
		dh := int(math.Round(bh * scale))
		dx := (w - dw) / 2
		dy := (h - dh) / 2
		xdraw.CatmullRom.Scale(canvas, image.Rect(dx, dy, dx+dw, dy+dh), baseImg, baseImg.Bounds(), xdraw.Over, nil)
	}

	// 3. Gerar QR Code 100% OFFLINE no formato oficial Wi-Fi WPA
	wifiPayload := fmt.Sprintf("WIFI:T:WPA;S:%s;P:%s;;", escapeWifiField(opts.SSID), escapeWifiField(opts.Password))
	qr, err := qrcode.New(wifiPayload, qrcode.Medium)
	if err != nil {
		return nil, fmt.Errorf("falha ao gerar QR Code offline: %w", err)
	}
	qr.BackgroundColor = color.White
	qr.ForegroundColor = color.Black

	// Escala proporcional baseada na altura da tela (referencia: 768px)
	sf := float64(h) / 768.0
	if sf < 0.85 {
		sf = 0.85
	}
	if sf > 1.8 {
		sf = 1.8
	}
	sc := func(v float64) int { return int(math.Round(v * sf)) }

	cardW := sc(248)
	cardH := sc(318)
	if !opts.ShowPassword {
		cardH = sc(294)
	}
	marginX := sc(28)
	marginBottom := sc(62) // acima da barra de tarefas
	marginTop := sc(28)
	radius := sc(18)

	var cardX, cardY int
	switch strings.ToLower(strings.TrimSpace(opts.Position)) {
	case "bottom-left":
		cardX = marginX
		cardY = h - cardH - marginBottom
	case "top-right":
		cardX = w - cardW - marginX
		cardY = marginTop
	case "top-left":
		cardX = marginX
		cardY = marginTop
	default: // bottom-right
		cardX = w - cardW - marginX
		cardY = h - cardH - marginBottom
	}

	// Sombra suave + card branco + barra superior de destaque
	fillRoundedRect(canvas, cardX+sc(4), cardY+sc(6), cardW, cardH, radius, color.RGBA{0, 0, 0, 75})
	fillRoundedRect(canvas, cardX, cardY, cardW, cardH, radius, color.RGBA{255, 255, 255, 255})
	accent := parseHexColor(opts.AccentHex, color.RGBA{166, 206, 57, 255})
	fillTopAccentBar(canvas, cardX, cardY, cardW, sc(8), radius, accent)

	// Desenhar QR Code nitido (NearestNeighbor)
	qrSize := sc(184)
	qrImg := qr.Image(qrSize)
	qrX := cardX + (cardW-qrSize)/2
	qrY := cardY + sc(48)
	xdraw.NearestNeighbor.Scale(canvas, image.Rect(qrX, qrY, qrX+qrSize, qrY+qrSize), qrImg, qrImg.Bounds(), xdraw.Src, nil)

	// Textos embutidos com TrueType Go Bold / Regular (suporte total a acentos PT-BR)
	titleFace, err := loadFontFace(gobold.TTF, 13.0*sf)
	if err != nil {
		return nil, err
	}
	defer titleFace.Close()

	ssidFace, err := loadFontFace(gobold.TTF, 10.5*sf)
	if err != nil {
		return nil, err
	}
	defer ssidFace.Close()

	passFace, err := loadFontFace(goregular.TTF, 10.5*sf)
	if err != nil {
		return nil, err
	}
	defer passFace.Close()

	subFace, err := loadFontFace(goregular.TTF, 8.5*sf)
	if err != nil {
		return nil, err
	}
	defer subFace.Close()

	title := opts.CardTitle
	if strings.TrimSpace(title) == "" {
		title = "Wi-Fi Clientes"
	}
	subtitle := opts.CardSubtitle
	if strings.TrimSpace(subtitle) == "" {
		subtitle = "Aponte a câmera para conectar"
	}

	// Garantir cor de texto escura legivel mesmo se o fundo original for claro
	textPrimary := bgColor
	luma := 0.299*float64(bgColor.R) + 0.587*float64(bgColor.G) + 0.114*float64(bgColor.B)
	if luma > 140 {
		textPrimary = color.RGBA{0, 77, 31, 255}
	}
	textDark := color.RGBA{30, 41, 35, 255}
	textMuted := color.RGBA{100, 115, 105, 255}

	cx := cardX + cardW/2
	drawCenteredText(canvas, title, titleFace, textPrimary, cx, cardY+sc(36))
	drawCenteredText(canvas, "Rede: "+opts.SSID, ssidFace, textPrimary, cx, qrY+qrSize+sc(22))

	if opts.ShowPassword {
		drawCenteredText(canvas, "Senha: "+opts.Password, passFace, textDark, cx, qrY+qrSize+sc(44))
		drawCenteredText(canvas, subtitle, subFace, textMuted, cx, qrY+qrSize+sc(66))
	} else {
		drawCenteredText(canvas, subtitle, subFace, textMuted, cx, qrY+qrSize+sc(46))
	}

	return canvas, nil
}

func RenderToPNGBytes(opts RenderOptions) ([]byte, error) {
	img, err := RenderImage(opts)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func RenderToFile(opts RenderOptions, outputPath string) error {
	img, err := RenderImage(opts)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return err
	}
	f, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	defer f.Close()

	ext := strings.ToLower(filepath.Ext(outputPath))
	if ext == ".jpg" || ext == ".jpeg" {
		return jpeg.Encode(f, img, &jpeg.Options{Quality: 95})
	}
	return png.Encode(f, img)
}
