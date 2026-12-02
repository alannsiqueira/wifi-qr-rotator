package assets

import (
	"bytes"
	"testing"
)

func TestAppIconICOFrames(t *testing.T) {
	pngSig := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

	cases := []struct {
		desired int
		wantW   int
	}{
		{16, 16},
		{20, 24},
		{24, 24},
		{32, 32},
		{48, 48},
		{64, 64},
		{128, 128},
		{256, 256},
		{512, 256},
	}

	for _, tc := range cases {
		frame, gotW, err := SelectICOFrame(AppIconICO, tc.desired)
		if err != nil {
			t.Fatalf("SelectICOFrame(%d) retornou erro: %v", tc.desired, err)
		}
		if gotW != tc.wantW {
			t.Errorf("SelectICOFrame(%d) largura=%d, esperado=%d", tc.desired, gotW, tc.wantW)
		}
		if !bytes.HasPrefix(frame, pngSig) {
			t.Errorf("SelectICOFrame(%d) frame não inicia com assinatura PNG", tc.desired)
		}
	}
}
