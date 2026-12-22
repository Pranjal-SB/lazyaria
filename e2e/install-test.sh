#!/bin/sh
# Tests install.sh against a release built from this checkout and served
# from a local HTTP server, inside fresh containers.
#
#   e2e/install-test.sh [image...]     (default: the images below)
#
# Needs go, python3 and docker. Inside a container the script runs itself
# with --in-container to make the checks.
set -eu

images="ubuntu:24.04 debian:stable-slim fedora:latest alpine:latest archlinux:latest"
version=0.0.1

fail() {
	printf 'FAIL: %s\n' "$*" >&2
	exit 1
}

# check runs inside a container, as root, with /install.sh and the server
# at $LAZYARIA_BASE_URL.
check() {
	# Ubuntu and Debian images have neither curl nor wget: test both.
	if command -v apt-get >/dev/null; then
		apt-get update -qq >/dev/null
		if grep -q ubuntu /etc/os-release; then dl=curl; else dl=wget; fi
		DEBIAN_FRONTEND=noninteractive apt-get install -y -qq "$dl" ca-certificates >/dev/null
	fi
	bin=$HOME/.local/bin
	base=$LAZYARIA_BASE_URL

	echo "== a tampered checksum aborts"
	if out=$(LAZYARIA_BASE_URL=$base/tampered sh /install.sh --bin-dir /tmp/t 2>&1 </dev/null); then
		fail "tampered install succeeded: $out"
	fi
	echo "$out" | grep -q "checksum mismatch" || fail "no mismatch message: $out"
	[ ! -e /tmp/t/lazyaria ] || fail "tampered binary installed"

	echo "== no release published"
	if out=$(LAZYARIA_BASE_URL=$base/none sh /install.sh --bin-dir /tmp/r 2>&1 </dev/null); then
		fail "install with no release succeeded: $out"
	fi
	echo "$out" | grep -q "no lazyaria release is published yet" || fail "no clear message: $out"
	[ ! -e /tmp/r/lazyaria ] || fail "binary installed with no release"

	echo "== --no-laria"
	sh /install.sh --bin-dir /tmp/n --no-laria --no-aria2 </dev/null >/dev/null || fail "--no-laria install"
	[ -x /tmp/n/lazyaria ] && [ ! -e /tmp/n/laria ] || fail "--no-laria made laria"

	echo "== a laria that is not ours stays"
	mkdir -p /tmp/f && echo mine >/tmp/f/laria
	sh /install.sh --bin-dir /tmp/f --no-aria2 </dev/null >/dev/null 2>&1 || fail "install next to a foreign laria"
	[ "$(cat /tmp/f/laria)" = mine ] || fail "foreign laria overwritten"

	echo "== a pinned version"
	sh /install.sh --version "v$version" --bin-dir /tmp/p --no-aria2 </dev/null >/dev/null || fail "pinned install"
	/tmp/p/lazyaria version | grep -qE "^lazyaria $version( |$)" || fail "pinned: wrong version"

	# Last, so the receipt points here for --uninstall.
	echo "== install, piped into sh, no terminal"
	out=$(cat /install.sh | sh 2>&1) || fail "install: $out"
	echo "$out"
	"$bin/lazyaria" version | grep -qE "^lazyaria $version( |$)" || fail "wrong version"
	[ "$(readlink "$bin/laria")" = lazyaria ] || fail "laria is not a link to lazyaria"
	"$bin/laria" version >/dev/null || fail "laria does not run"
	grep -q '"source": "script"' "$HOME/.local/share/lazyaria/install.json" || fail "no receipt"
	echo "$out" | grep -q "Install aria2 with: " || fail "no aria2 hint"
	echo "$out" | grep -q "is not on your PATH" || fail "no PATH hint"
	# No browser here, so there is nothing to connect and nothing to say.
	echo "$out" | grep -q 'lazyaria browser install' && fail "browser hint with no browser"
	[ -f "$HOME/.local/share/lazyaria/lazyaria-$version.crx" ] || fail "extension file not kept"
	# Piped into sh there is no terminal, so nothing may have been asked.
	echo "$out" | grep -q "Connect your browsers?" && fail "asked about browsers with no terminal"
	echo "$out" | grep -q "Add lazyaria to your app list?" && fail "asked about the app list with no terminal"
	echo "$out" | grep -q "Open magnet links" && fail "asked about magnet links with no terminal"
	[ ! -e "$HOME/.local/share/applications/in.psbhatnagar.lazyaria.desktop" ] || fail "app entry installed without asking"

	echo "== yt-dlp and a JavaScript runtime: hints without a terminal, no question"
	echo "$out" | grep -q "yt-dlp is optional" || fail "no yt-dlp hint"
	echo "$out" | grep -q "Install it now with" && fail "asked to install with no terminal"
	mkdir -p /tmp/fakeyt
	printf '#!/bin/sh\necho 2026.12.12\n' >/tmp/fakeyt/yt-dlp
	printf '#!/bin/sh\necho v22.1.0\n' >/tmp/fakeyt/node
	chmod +x /tmp/fakeyt/yt-dlp /tmp/fakeyt/node
	out=$(cat /install.sh | PATH=/tmp/fakeyt:$PATH sh 2>&1) || fail "install with yt-dlp and node: $out"
	echo "$out" | grep -q "yt-dlp is optional" && fail "yt-dlp hint though yt-dlp is installed"
	echo "$out" | grep -q "JavaScript runtime" && fail "runtime hint though node is installed"
	rm /tmp/fakeyt/node
	out=$(cat /install.sh | PATH=/tmp/fakeyt:$PATH sh 2>&1) || fail "install with yt-dlp only: $out"
	echo "$out" | grep -q "need a JavaScript runtime" || fail "no runtime hint"
	out=$(PATH=/tmp/fakeyt:$PATH sh /install.sh --no-js-runtime </dev/null 2>&1) || fail "--no-js-runtime: $out"
	echo "$out" | grep -q "JavaScript runtime" && fail "--no-js-runtime still spoke"
	out=$(sh /install.sh --no-ytdlp </dev/null 2>&1) || fail "--no-ytdlp: $out"
	echo "$out" | grep -q "yt-dlp" && fail "--no-ytdlp still spoke"
	if out=$(sh /install.sh --js-runtime ruby </dev/null 2>&1); then fail "bad runtime accepted"; fi
	echo "$out" | grep -q "takes deno, node, quickjs or none" || fail "no runtime message: $out"
	rm -rf /tmp/fakeyt

	echo "== a browser that is broken still gets the hint"
	# A chromium on PATH with a profile, and a host file that is not ours: status exits 1.
	mkdir -p /tmp/fakebin "$HOME/.config/chromium/Default" "$HOME/.config/chromium/NativeMessagingHosts"
	printf '#!/bin/sh\n' >/tmp/fakebin/chromium
	chmod +x /tmp/fakebin/chromium
	echo '{}' >"$HOME/.config/chromium/NativeMessagingHosts/in.psbhatnagar.lazyaria.json"
	PATH=/tmp/fakebin:$PATH "$bin/lazyaria" browser status --json >/dev/null && fail "status of a broken browser exited 0"
	out=$(cat /install.sh | PATH=/tmp/fakebin:$PATH sh 2>&1) || fail "install with a browser: $out"
	echo "$out" | grep -q 'Run "lazyaria browser install" to connect your browsers.' || fail "no browser hint: $out"
	rm -rf /tmp/fakebin "$HOME/.config/chromium"

	echo "== --uninstall"
	"$bin/lazyaria" desktop install app >/dev/null || fail "desktop install app"
	[ -e "$HOME/.local/share/applications/in.psbhatnagar.lazyaria.desktop" ] || fail "desktop install wrote no app entry"
	out=$(sh /install.sh --uninstall 2>&1) || fail "uninstall: $out"
	echo "$out"
	[ ! -e "$bin/lazyaria" ] && [ ! -L "$bin/laria" ] || fail "binary or laria left behind"
	[ ! -e "$HOME/.local/share/applications/in.psbhatnagar.lazyaria.desktop" ] || fail "app entry left behind"
	[ ! -e "$HOME/.local/share/icons/hicolor/256x256/apps/in.psbhatnagar.lazyaria.png" ] || fail "app icon left behind"
	[ ! -e "$HOME/.local/share/lazyaria/install.json" ] || fail "receipt left behind"
	[ ! -e "$HOME/.local/share/lazyaria/lazyaria-$version.crx" ] || fail "extension file left behind"
	echo "$out" | grep -q ".config/lazyaria" || fail "config path not printed"
	echo "PASS"
}

if [ "${1:-}" = --in-container ]; then
	check
	exit 0
fi

root=$(cd "$(dirname "$0")/.." && pwd)
[ $# -gt 0 ] && images=$*
work=$(mktemp -d)
trap 'kill "$server" 2>/dev/null; rm -rf "$work"' EXIT

# A release the way GoReleaser lays it out, under both the latest and the
# tagged path, plus a copy whose checksums.txt does not match.
srv=$work/srv
rel=$srv/latest/download
mkdir -p "$rel" "$srv/download" "$srv/tampered/latest/download" "$work/pkg"
(cd "$root" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
	-ldflags "-X github.com/Pranjal-SB/lazyaria/internal/buildinfo.Version=$version" \
	-o "$work/pkg/lazyaria" .)
printf 'dummy extension file\n' >"$work/pkg/lazyaria.crx"
tar -czf "$rel/lazyaria_linux_amd64.tar.gz" -C "$work/pkg" lazyaria lazyaria.crx
(cd "$rel" && sha256sum lazyaria_linux_amd64.tar.gz >checksums.txt)
cp -r "$rel" "$srv/download/v$version"
cp "$rel/lazyaria_linux_amd64.tar.gz" "$srv/tampered/latest/download/"
sed "s/^[0-9a-f]*/$(printf '%064d' 0)/" "$rel/checksums.txt" >"$srv/tampered/latest/download/checksums.txt"

port=$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])')
python3 -m http.server -b 127.0.0.1 -d "$srv" "$port" >/dev/null 2>&1 &
server=$!
i=0
until curl -fs "http://127.0.0.1:$port/" >/dev/null; do
	i=$((i + 1))
	[ $i -lt 50 ] || fail "the test server did not start"
	sleep 0.1
done

for image in $images; do
	echo "### $image"
	docker run --rm --network host \
		-e LAZYARIA_BASE_URL="http://127.0.0.1:$port" \
		-v "$root/install.sh:/install.sh:ro" \
		-v "$root/e2e/install-test.sh:/install-test.sh:ro" \
		"$image" sh /install-test.sh --in-container || fail "$image"
done
echo "all images passed"
