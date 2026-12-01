package updater

import "testing"

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		cur, lat string
		want     bool
	}{
		{"v1.1.0", "v1.2.0", true},
		{"v1.2.0", "v1.2.0", false},
		{"v1.2.0", "v1.1.9", false},
		{"v1.2.0", "v2.0.0", true},
		{"v1.0.0-dev", "v1.0.0", true},
		{"v1.2.1", "v1.2.10", true},
	}
	for _, tc := range cases {
		if got := IsNewerVersion(tc.cur, tc.lat); got != tc.want {
			t.Errorf("IsNewerVersion(%q, %q) = %v, want %v", tc.cur, tc.lat, got, tc.want)
		}
	}
}
