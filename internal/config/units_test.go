package config

import "testing"

// A size above zero that rounds down to no bytes is an error, not 0,
// which would mean no limit at all.
func TestParseSizeRejectsBelowOneByte(t *testing.T) {
	for _, s := range []string{"0.5", "0.0001K", "1e-12M"} {
		if n, err := ParseSize(s); err == nil {
			t.Errorf("ParseSize(%q) = %d, want an error", s, n)
		}
	}
	for s, want := range map[string]int64{"0": 0, "0.0": 0, "0.5K": 512, "1": 1} {
		if n, err := ParseSize(s); err != nil || n != want {
			t.Errorf("ParseSize(%q) = %d, %v; want %d", s, n, err, want)
		}
	}
}

func TestFormatSizeRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		n    int64
		want string
	}{
		{0, "0"}, {1, "1"}, {1023, "1023"}, {1024, "1K"}, {1536, "1536"}, {512 << 10, "512K"},
		{2 << 20, "2M"}, {3 << 30, "3G"}, {5 << 40, "5T"}, {1<<40 + 1<<20, "1048577M"}, {1<<50 + 1<<10, "1099511627777K"},
	} {
		got := FormatSize(tc.n)
		if got != tc.want {
			t.Errorf("FormatSize(%d) = %q, want %q", tc.n, got, tc.want)
		}
		if back, err := ParseSize(got); err != nil || back != tc.n {
			t.Errorf("ParseSize(%q) = %d, %v; want %d", got, back, err, tc.n)
		}
	}
}
