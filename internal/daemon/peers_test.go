package daemon

import "testing"

func TestPeerClient(t *testing.T) {
	const tail = "%00%01%02%03%04%05%06%07%08%09%0A%0B"
	for _, tc := range []struct{ id, want string }{
		{"A2%2D1%2D37%2D0%2D%8Fy%DA%3A%EE%5Em%00%C2%CE", "aria2 1.37.0"},
		{"A2%2Dx%2D37%2D0%2D%8Fy", "aria2"},
		{"%2DqB4650%2D" + tail, "qBittorrent"},
		{"%2DTR4060%2D" + tail, "Transmission"},
		{"%2DUT3550%2D" + tail, "µTorrent"},
		{"%2DLT2000%2D" + tail, "libtorrent"},
		{"%2Dlt0D80%2D" + tail, "rTorrent"},
		{"%2DDE13F0%2D" + tail, "Deluge"},
		{"%2DZZ1000%2D" + tail, ""},
		{"M7%2D4%2D2%2D%2D" + tail, ""},
		{"%Z1", ""},
		{"", ""},
	} {
		if got := peerClient(tc.id); got != tc.want {
			t.Errorf("peerClient(%q) = %q, want %q", tc.id, got, tc.want)
		}
	}
}

func TestPeerProgress(t *testing.T) {
	for _, tc := range []struct {
		bits   string
		pieces int
		seeder bool
		want   int
	}{
		{"ffff", 16, false, 100},
		{"0000", 16, false, 0},
		{"f0", 8, false, 50},
		{"ff", 5, false, 100}, // pad bits ignored
		{"00", 8, true, 100},
		{"", 0, false, 0},
		{"zz", 8, false, 0},
	} {
		if got := peerProgress(tc.bits, tc.pieces, tc.seeder); got != tc.want {
			t.Errorf("peerProgress(%q, %d, %v) = %d, want %d", tc.bits, tc.pieces, tc.seeder, got, tc.want)
		}
	}
}
