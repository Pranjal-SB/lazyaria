package daemon

import (
	"net/url"
	"strings"
)

// clients maps the two letters of an Azureus-style peer id (-XXvvvv-) to a
// name.
// shortcut: names only, no versions except aria2; extend the table when users ask.
var clients = map[string]string{
	"qB": "qBittorrent", "TR": "Transmission", "UT": "µTorrent", "UM": "µTorrent",
	"LT": "libtorrent", "lt": "rTorrent", "DE": "Deluge", "AZ": "Vuze", "BI": "BiglyBT",
	"BT": "BitTorrent", "KT": "KTorrent", "FD": "Free Download Manager", "WW": "WebTorrent", "XL": "Xunlei",
}

// peerClient names the client behind a peer id as aria2 reports it
// (percent-encoded); "" when it names none we know.
func peerClient(peerID string) string {
	id, err := url.PathUnescape(peerID)
	if err != nil {
		return ""
	}
	if strings.HasPrefix(id, "A2-") {
		parts := strings.Split(id, "-")
		if len(parts) >= 4 && allDigits(parts[1]) && allDigits(parts[2]) && allDigits(parts[3]) {
			return "aria2 " + strings.Join(parts[1:4], ".")
		}
		return "aria2"
	}
	if len(id) >= 8 && id[0] == '-' && id[7] == '-' {
		return clients[id[1:3]]
	}
	return ""
}

func allDigits(s string) bool {
	for _, c := range []byte(s) {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

// peerProgress is the percent of the torrent's pieces a peer has: a seeder
// all, else the set bits among the first pieces bits.
func peerProgress(bitfield string, pieces int, seeder bool) int {
	if seeder {
		return 100
	}
	if pieces <= 0 {
		return 0
	}
	n := 0
	for p := 0; p < pieces && p/4 < len(bitfield); p++ {
		if v, ok := hexVal(bitfield[p/4]); ok && v&(8>>(p%4)) != 0 {
			n++
		}
	}
	return n * 100 / pieces
}
