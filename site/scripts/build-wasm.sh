#!/bin/sh
# Builds the terminal interface for the browser into site/public/tui/.
set -eu

root=$(cd "$(dirname "$0")/../.." && pwd)
site=$root/site
budget=3000000
. "$site/scripts/forks.env"

command -v brotli >/dev/null || { echo "brotli not found" >&2; exit 1; }

# A checkout already at the right SHA is reused as is, local edits included.
# fetch DIR URL SHA: a shallow checkout of SHA in DIR, skipped when already there.
fetch() {
	if [ "$(git -C "$1" rev-parse HEAD 2>/dev/null || true)" = "$3" ]; then return; fi
	rm -rf "$1"
	git init -q "$1"
	git -C "$1" fetch -q --depth 1 "$2" "$3"
	git -C "$1" checkout -q FETCH_HEAD
}
fetch "$site/.forks/bubbletea" "$BUBBLETEA_URL" "$BUBBLETEA_SHA"
fetch "$site/.forks/clipboard" "$CLIPBOARD_URL" "$CLIPBOARD_SHA"

mkdir -p "$site/public/tui"
cd "$root"
GOWORK=$site/go.work GOOS=js GOARCH=wasm go vet ./cmd/lazyaria-web
GOWORK=$site/go.work GOOS=js GOARCH=wasm go build -trimpath -ldflags='-s -w' \
	-o "$site/public/tui/lazyaria.wasm" ./cmd/lazyaria-web
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$site/public/tui/wasm_exec.js"

raw=$(wc -c <"$site/public/tui/lazyaria.wasm")
br=$(brotli -q 11 -c "$site/public/tui/lazyaria.wasm" | wc -c)
echo "lazyaria.wasm: $raw bytes, $br bytes brotli (budget $budget)"
if [ "$br" -eq 0 ] || [ "$br" -gt "$budget" ]; then
	echo "brotli size is 0 or over budget" >&2
	exit 1
fi
