package config

import "testing"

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
