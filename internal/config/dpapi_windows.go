//go:build windows

package config

import (
	"encoding/base64"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

func ProtectString(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	in := []byte(plain)
	var inBlob windows.DataBlob
	inBlob.Size = uint32(len(in))
	inBlob.Data = &in[0]

	var outBlob windows.DataBlob
	if err := windows.CryptProtectData(&inBlob, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &outBlob); err != nil {
		return "", fmt.Errorf("DPAPI CryptProtectData falhou: %w", err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(outBlob.Data)))

	out := unsafe.Slice(outBlob.Data, outBlob.Size)
	cp := make([]byte, len(out))
	copy(cp, out)
	return base64.StdEncoding.EncodeToString(cp), nil
}

func UnprotectString(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("base64 invalido no segredo DPAPI: %w", err)
	}
	if len(raw) == 0 {
		return "", nil
	}

	var inBlob windows.DataBlob
	inBlob.Size = uint32(len(raw))
	inBlob.Data = &raw[0]

	var outBlob windows.DataBlob
	if err := windows.CryptUnprotectData(&inBlob, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &outBlob); err != nil {
		return "", fmt.Errorf("DPAPI CryptUnprotectData falhou: %w", err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(outBlob.Data)))

	out := unsafe.Slice(outBlob.Data, outBlob.Size)
	return string(out), nil
}
