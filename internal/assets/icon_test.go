package assets

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestAppIconICOFrames(t *testing.T) {
	pngSig := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

	cases := []struct {
		desired int
		wantW   int
		wantPNG bool
	}{
		{16, 16, false},
		{20, 24, false},
		{24, 24, false},
		{32, 32, false},
		{48, 48, false},
		{64, 64, false},
		{128, 256, true},
		{256, 256, true},
		{512, 256, true},
	}

	for _, tc := range cases {
		frame, gotW, err := SelectICOFrame(AppIconICO, tc.desired)
		if err != nil {
			t.Fatalf("SelectICOFrame(%d) retornou erro: %v", tc.desired, err)
		}
		if gotW != tc.wantW {
			t.Errorf("SelectICOFrame(%d) largura=%d, esperado=%d", tc.desired, gotW, tc.wantW)
		}
		if tc.wantPNG {
			if !bytes.HasPrefix(frame, pngSig) {
				t.Errorf("SelectICOFrame(%d) frame 256px não inicia com assinatura PNG", tc.desired)
			}
			continue
		}
		// Microsoft ICO spec: tamanhos <=64px devem ser DIB 32-bit (BITMAPINFOHEADER 40 bytes)
		if len(frame) < 40 {
			t.Fatalf("SelectICOFrame(%d) DIB muito curto: %d bytes", tc.desired, len(frame))
		}
		biSize := binary.LittleEndian.Uint32(frame[0:4])
		biWidth := int32(binary.LittleEndian.Uint32(frame[4:8]))
		biHeight := int32(binary.LittleEndian.Uint32(frame[8:12]))
		biBitCount := binary.LittleEndian.Uint16(frame[14:16])
		if biSize != 40 || int(biWidth) != tc.wantW || int(biHeight) != tc.wantW*2 || biBitCount != 32 {
			t.Errorf("SelectICOFrame(%d) DIB inválido: biSize=%d w=%d h=%d bpp=%d", tc.desired, biSize, biWidth, biHeight, biBitCount)
		}
	}
}

func TestSelectICOFrameInvalidInputs(t *testing.T) {
	if _, _, err := SelectICOFrame(nil, 16); err == nil {
		t.Error("esperado erro para slice vazio")
	}
	if _, _, err := SelectICOFrame([]byte{1, 2, 3, 4, 5, 6}, 16); err == nil {
		t.Error("esperado erro para cabeçalho ICO inválido")
	}
}
