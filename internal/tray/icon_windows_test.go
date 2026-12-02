//go:build windows

package tray

import "testing"

func TestLoadEmbeddedIcon(t *testing.T) {
	for _, sz := range []int{16, 24, 32, 48} {
		h := loadEmbeddedIcon(sz, sz)
		if h == 0 {
			t.Fatalf("loadEmbeddedIcon(%d, %d) retornou 0", sz, sz)
		}
		procDestroyIcon.Call(h)
	}
}
