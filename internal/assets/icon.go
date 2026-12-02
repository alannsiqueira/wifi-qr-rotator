package assets

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
)

// AppIconICO contém o ícone multi-resolução (16..256 px) do Wi-Fi QR Rotator.
//
//go:embed icon.ico
var AppIconICO []byte

// SelectICOFrame extrai o frame (PNG/BMP) mais adequado de um arquivo .ICO
// para o tamanho desejado em pixels (preferindo correspondência exata, depois
// o menor frame >= desiredPx e, por fim, o maior disponível).
func SelectICOFrame(ico []byte, desiredPx int) ([]byte, int, error) {
	if len(ico) < 6 {
		return nil, 0, errors.New("arquivo ICO inválido (cabeçalho curto)")
	}
	reserved := binary.LittleEndian.Uint16(ico[0:2])
	typ := binary.LittleEndian.Uint16(ico[2:4])
	count := int(binary.LittleEndian.Uint16(ico[4:6]))
	if reserved != 0 || typ != 1 || count <= 0 {
		return nil, 0, fmt.Errorf("cabeçalho ICO inválido (reserved=%d type=%d count=%d)", reserved, typ, count)
	}
	if len(ico) < 6+count*16 {
		return nil, 0, errors.New("arquivo ICO truncado na tabela de diretórios")
	}

	if desiredPx <= 0 {
		desiredPx = 32
	}

	bestIdx := -1
	bestW := 0
	bestOff := 0
	bestSize := 0

	for i := 0; i < count; i++ {
		off := 6 + i*16
		w := int(ico[off])
		if w == 0 {
			w = 256
		}
		size := int(binary.LittleEndian.Uint32(ico[off+8 : off+12]))
		imgOff := int(binary.LittleEndian.Uint32(ico[off+12 : off+16]))
		if size <= 0 || imgOff < 0 || imgOff+size > len(ico) {
			continue
		}

		if bestIdx == -1 {
			bestIdx, bestW, bestOff, bestSize = i, w, imgOff, size
			if w == desiredPx {
				break
			}
			continue
		}

		if w == desiredPx {
			bestIdx, bestW, bestOff, bestSize = i, w, imgOff, size
			break
		}

		// Preferir frames >= desiredPx (e entre eles, o menor); senão, o maior disponível.
		currGE := w >= desiredPx
		bestGE := bestW >= desiredPx
		if currGE && !bestGE {
			bestIdx, bestW, bestOff, bestSize = i, w, imgOff, size
		} else if currGE && bestGE && w < bestW {
			bestIdx, bestW, bestOff, bestSize = i, w, imgOff, size
		} else if !currGE && !bestGE && w > bestW {
			bestIdx, bestW, bestOff, bestSize = i, w, imgOff, size
		}
	}

	if bestIdx == -1 {
		return nil, 0, errors.New("nenhum frame válido encontrado no ICO")
	}
	return ico[bestOff : bestOff+bestSize], bestW, nil
}
