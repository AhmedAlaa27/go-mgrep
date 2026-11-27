package update

import "testing"

func TestNewer(t *testing.T) {
	tests := []struct {
		latest, current string
		want            bool
	}{
		{"v0.2.0", "v0.1.0", true},
		{"v0.10.0", "v0.9.0", true}, // numeric, not string, comparison
		{"v1.0.0", "v0.99.99", true},
		{"v0.1.0", "v0.1.0", false},
		{"v0.1.0", "v0.2.0", false},
		{"v0.2.0", "v0.1.0-3-gabc123", true}, // git describe output
		{"v0.1.0", "v0.1.0-3-gabc123", false},
		{"", "v0.1.0", false}, // no release yet / failed fetch
		{"v0.2.0", "dev", false},
		{"v0.2", "v0.1.0", false},
	}
	for _, tt := range tests {
		if got := newer(tt.latest, tt.current); got != tt.want {
			t.Errorf("newer(%q, %q) = %v, want %v", tt.latest, tt.current, got, tt.want)
		}
	}
}
