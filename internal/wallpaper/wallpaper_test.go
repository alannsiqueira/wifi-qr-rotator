package wallpaper

import (
	"crypto/sha256"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestRenderToFilePreservesBaseLogo(t *testing.T) {
	tmp := t.TempDir()
	logoPath := filepath.Join(tmp, "logo.png")

	// Cria um logo de teste
	srcImg := image.NewRGBA(image.Rect(0, 0, 400, 200))
	bg := color.RGBA{0, 77, 31, 255}
	for y := 0; y < 200; y++ {
		for x := 0; x < 400; x++ {
			srcImg.Set(x, y, bg)
		}
	}
	f, err := os.Create(logoPath)
	if err != nil {
		t.Fatalf("criar logo teste falhou: %v", err)
	}
	if err := png.Encode(f, srcImg); err != nil {
		f.Close()
		t.Fatalf("png.Encode falhou: %v", err)
	}
	f.Close()

	origBytes, err := os.ReadFile(logoPath)
	if err != nil {
		t.Fatalf("ReadFile logo falhou: %v", err)
	}
	origHash := sha256.Sum256(origBytes)

	for _, pos := range []string{"bottom-right", "bottom-left", "top-right", "top-left"} {
		outPath := filepath.Join(tmp, "wall_"+pos+".jpg")
		err := RenderToFile(RenderOptions{
			BaseLogoPath: logoPath,
			SSID:         "ciablumenau",
			Password:     "cia12345",
			CardTitle:    "Wi-Fi Clientes",
			CardSubtitle: "Aponte a câmera",
			Position:     pos,
			ShowPassword: true,
			AccentHex:    "#A6CE39",
			Width:        1366,
			Height:       768,
		}, outPath)
		if err != nil {
			t.Fatalf("RenderToFile(%s) falhou: %v", pos, err)
		}

		of, err := os.Open(outPath)
		if err != nil {
			t.Fatalf("abrir saída %s falhou: %v", outPath, err)
		}
		decoded, err := jpeg.Decode(of)
		of.Close()
		if err != nil {
			t.Fatalf("jpeg.Decode(%s) falhou: %v", pos, err)
		}
		if decoded.Bounds().Dx() != 1366 || decoded.Bounds().Dy() != 768 {
			t.Errorf("dimensão inesperada para %s: %dx%d", pos, decoded.Bounds().Dx(), decoded.Bounds().Dy())
		}
	}

	// Garante que o arquivo original BaseLogoPath NUNCA é modificado
	afterBytes, err := os.ReadFile(logoPath)
	if err != nil {
		t.Fatalf("ReadFile pós-render falhou: %v", err)
	}
	if sha256.Sum256(afterBytes) != origHash {
		t.Fatal("BaseLogoPath foi modificado indevidamente durante o render!")
	}
}
