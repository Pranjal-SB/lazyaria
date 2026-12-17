#!/bin/sh
# Installs lazyaria from its GitHub release:
#
#   curl -fsSL https://lazyaria.psbhatnagar.in/install.sh | sh
#
# Run it with --help for the options. The whole script is one function that
# runs on the last line, so a download cut short does nothing.
set -eu

usage() {
	cat <<'EOF'
Install lazyaria, a download manager for the terminal.

usage: install.sh [options]

  --version X    install version X (default: the latest release)
  --bin-dir DIR  install into DIR (default: ~/.local/bin)
  --no-laria     do not add the short name laria
  --with-aria2   install aria2 if it is missing, without asking
  --no-aria2     never install aria2 and never ask
  --with-ytdlp   install yt-dlp (video pages) if it is missing, without asking
  --no-ytdlp     never install yt-dlp and never ask
  --js-runtime R install the JavaScript runtime R (deno, node, quickjs) if it
                 is missing, without asking; R = none never asks
  --no-js-runtime  same as --js-runtime none
  --uninstall    remove lazyaria, laria and the install receipt
  -h, --help     show this help

Environment: LAZYARIA_VERSION, LAZYARIA_BIN_DIR and LAZYARIA_NO_LARIA=1
do the same as --version, --bin-dir and --no-laria.
EOF
}

say() { printf '%s\n' "$*"; }
warn() { printf 'warning: %s\n' "$*" >&2; }
die() {
	printf 'error: %s\n' "$*" >&2
	exit 1
}
has() { command -v "$1" >/dev/null 2>&1; }

# fetch URL FILE downloads over HTTPS only (plain HTTP is allowed only for
# the test override LAZYARIA_BASE_URL). It returns 4 when the server
# answers 404 (not found), and 1 on any other failure.
fetch() {
	if has curl; then
		code=$(curl -sSL --proto "$proto" --proto-redir "$proto" --tlsv1.2 -o "$2" -w '%{http_code}' "$1") || return 1
		case $code in
		2??) return 0 ;;
		404) return 4 ;;
		esac
		warn "the server answered HTTP $code for $1"
		return 1
	elif has wget; then
		# The response headers (-S) are how both GNU and BusyBox wget
		# tell a 404 apart from other failures.
		wget -S -O "$2" "$1" 2>"$2.log" && return 0
		grep -q 'HTTP/[0-9.]* 404' "$2.log" && return 4
		cat "$2.log" >&2
		return 1
	else
		die "curl or wget is needed to download lazyaria"
	fi
}

sha256() {
	if has sha256sum; then
		sha256sum "$1" | cut -d' ' -f1
	elif has shasum; then
		shasum -a 256 "$1" | cut -d' ' -f1
	elif has sha256; then
		sha256 -q "$1"
	else
		die "sha256sum, shasum or sha256 is needed to check the download"
	fi
}

detect_platform() {
	case $(uname -s) in
	Linux) os=linux ;;
	Darwin) os=darwin ;;
	FreeBSD) os=freebsd ;;
	*) os=unsupported ;;
	esac
	case $(uname -m) in
	x86_64 | amd64) arch=amd64 ;;
	aarch64 | arm64) arch=arm64 ;;
	*) arch=unsupported ;;
	esac
	if [ "$os" = unsupported ] || [ "$arch" = unsupported ] || [ "$os/$arch" = freebsd/arm64 ]; then
		die "no prebuilt lazyaria for $(uname -s) $(uname -m). Build it from source:
  go install github.com/Pranjal-SB/lazyaria@latest"
	fi
}

# aria2_command prints the command that installs aria2 here, or nothing.
aria2_command() {
	if [ "$os" = darwin ]; then
		has brew && echo "brew install aria2"
		return 0
	fi
	if has apt-get; then
		echo "apt-get install -y aria2"
	elif has dnf; then
		echo "dnf install -y aria2"
	elif has pacman; then
		echo "pacman -S --noconfirm aria2"
	elif has zypper; then
		echo "zypper install -y aria2"
	elif has apk; then
		echo "apk add aria2"
	elif has pkg; then
		echo "pkg install -y aria2"
	fi
}

# offer_install LABEL MODE COMMAND installs with COMMAND when MODE is yes, or
# when MODE is ask and the person says yes on the terminal; otherwise it prints
# the command. System package managers get sudo (or doas) unless we are root.
offer_install() {
	sudo=
	case ${3%% *} in
	apt-get | dnf | pacman | zypper | apk | pkg)
		if [ "$(id -u)" != 0 ]; then
			sudo=sudo
			if ! has sudo && has doas; then sudo=doas; fi
		fi
		;;
	esac
	go=$2
	if [ "$go" = ask ]; then
		go=no
		# Piped into sh, stdin is the script, so the question uses the terminal.
		if (true </dev/tty) 2>/dev/null; then
			printf 'Install it now with "%s"? [y/N] ' "${sudo:+$sudo }$3" >/dev/tty
			read -r answer </dev/tty || answer=
			case $answer in [yY]*) go=yes ;; esac
		fi
	fi
	if [ "$go" = yes ]; then
		if [ "${3%% *}" = apt-get ]; then $sudo apt-get update -qq || true; fi
		# shellcheck disable=SC2086 # a fixed command line, split on purpose
		if $sudo $3; then return 0; fi
		warn "installing $1 failed"
	fi
	say "Install $1 with: ${sudo:+$sudo }$3"
}

# ensure_aria2 asks before it installs aria2 (unless --with-aria2 or
# --no-aria2 decided already) and otherwise prints the command to run.
ensure_aria2() {
	has aria2c && return 0
	cmd=$(aria2_command)
	if [ -z "$cmd" ]; then
		say "lazyaria needs aria2. Install it with your package manager."
		return 0
	fi
	say "lazyaria needs aria2, which is not installed."
	offer_install aria2 "$aria2" "$cmd"
}

# ytdlp_command prints the command that installs yt-dlp here, or nothing.
# Debian and Ubuntu packages are too old for sites that change often, so
# there it is pipx or nothing.
ytdlp_command() {
	if [ "$os" = darwin ]; then
		has brew && echo "brew install yt-dlp"
		return 0
	fi
	if has pacman; then
		echo "pacman -S --noconfirm yt-dlp"
	elif has dnf; then
		echo "dnf install -y yt-dlp"
	elif has zypper; then
		echo "zypper install -y yt-dlp"
	elif has apk; then
		echo "apk add yt-dlp"
	elif has pkg; then
		echo "pkg install -y yt-dlp"
	elif has pipx; then
		echo "pipx install yt-dlp"
	fi
}

# ensure_ytdlp offers yt-dlp, which lets lazyaria download video pages. It is
# optional, so a failure to install it only warns. Third-party install scripts
# are never run: without a package the text says where to get it.
ensure_ytdlp() {
	[ "$ytdlp" = no ] && return 0
	has yt-dlp && return 0
	say "yt-dlp is optional. With it, lazyaria downloads video pages."
	cmd=$(ytdlp_command)
	if [ -z "$cmd" ]; then
		say "Install yt-dlp with pipx (pipx install yt-dlp) or from https://github.com/yt-dlp/yt-dlp/wiki/Installation"
		return 0
	fi
	offer_install yt-dlp "$ytdlp" "$cmd"
}

# runtime_present NAME tells whether that JavaScript runtime is installed in a
# version yt-dlp accepts (Node 22 or newer; Deno and QuickJS are not checked).
runtime_present() {
	case $1 in
	deno) has deno ;;
	quickjs) has qjs ;;
	node) has node && node -e 'process.exit(+process.versions.node.split(".")[0] >= 22 ? 0 : 1)' 2>/dev/null ;;
	esac
}

# runtime_command NAME prints the command that installs that runtime here, or
# nothing. Debian and Ubuntu are left out: their Node and QuickJS are too old.
runtime_command() {
	if [ "$os" = darwin ]; then
		if has brew; then
			case $1 in
			deno) echo "brew install deno" ;;
			node) echo "brew install node" ;;
			quickjs) echo "brew install quickjs" ;;
			esac
		fi
		return 0
	fi
	case $1 in
	deno)
		if has pacman; then echo "pacman -S --noconfirm deno"; fi
		;;
	node)
		if has pacman; then
			echo "pacman -S --noconfirm nodejs"
		elif has dnf; then
			echo "dnf install -y nodejs"
		elif has apk; then
			echo "apk add nodejs"
		elif has pkg; then
			echo "pkg install -y node"
		fi
		;;
	quickjs)
		if has pacman; then
			echo "pacman -S --noconfirm quickjs"
		elif has dnf; then
			echo "dnf install -y quickjs"
		elif has apk; then
			echo "apk add quickjs"
		fi
		;;
	esac
}

# runtime_hint prints where to get a runtime that has no package here.
runtime_hint() {
	case $1 in
	deno) say "Install Deno 2.3 or newer from https://deno.com" ;;
	node) say "Install Node 22 or newer from https://nodejs.org" ;;
	quickjs) say "Install QuickJS 2025-04-26 or newer from https://bellard.org/quickjs (the Debian and Ubuntu package is too old; use Deno or Node there)" ;;
	esac
}

# ensure_js_runtime offers a JavaScript runtime, which yt-dlp needs for some
# sites such as YouTube. With --js-runtime R it installs R when it is missing;
# otherwise it speaks only when none of Deno, Node and QuickJS is found.
ensure_js_runtime() {
	[ "$jsrt" = none ] && return 0
	mode=yes
	if [ "$jsrt" = ask ]; then
		for name in deno node quickjs; do
			runtime_present "$name" && return 0
		done
		mode=ask
		say "Some video sites, YouTube among them, need a JavaScript runtime for yt-dlp. None was found."
		name=deno
		[ -n "$(runtime_command deno)" ] || name=node
	else
		name=$jsrt
		runtime_present "$name" && return 0
	fi
	cmd=$(runtime_command "$name")
	if [ -z "$cmd" ]; then
		runtime_hint "$name"
		return 0
	fi
	offer_install "$name" "$mode" "$cmd"
}

data_dir() { echo "${XDG_DATA_HOME:-$HOME/.local/share}/lazyaria"; }

receipt_file() { echo "$(data_dir)/install.json"; }

# offer_browsers connects the browsers lazyaria finds, when there is one to
# connect. It asks on the terminal; piped into sh there is none, so it only
# says what to run. On an update the answer to the question defaults to no, so
# a browser you disconnected stays that way.
offer_browsers() {
	# The status exits 1 for a broken browser: keep what it printed anyway. An
	# older release prints nothing, and a machine may have nothing to connect.
	found=$("$bin_dir/lazyaria" browser status --json 2>/dev/null) || :
	case $found in *'"offer": true'*) ;; *) return 0 ;; esac
	if ! (true </dev/tty) 2>/dev/null; then
		say 'Run "lazyaria browser install" to connect your browsers.'
		return 0
	fi
	if [ -n "${old:-}" ]; then ask='[y/N]' dflt=n; else ask='[Y/n]' dflt=y; fi
	printf 'Connect your browsers? %s ' "$ask" >/dev/tty
	read -r answer </dev/tty || answer=n
	case ${answer:-$dflt} in [yY]*) ;; *) return 0 ;; esac
	"$bin_dir/lazyaria" browser install || warn "browser setup did not finish; run \"lazyaria doctor\""
}

# offer_desktop adds the app entry and the magnet and .torrent links, each only
# when it is not there yet. A part that is already set up is not asked about
# again, but one that was declined is asked on every run; an older release
# without the command asks nothing. It needs a terminal and a desktop OS; the
# answer defaults to no.
offer_desktop() {
	case $os in linux | freebsd) ;; *) return 0 ;; esac
	(true </dev/tty) 2>/dev/null || return 0
	for part in app links; do
		case $part in
		app) q='Add lazyaria to your app list? [y/N] ' ;;
		links) q='Open magnet links and .torrent files with lazyaria? [y/N] ' ;;
		esac
		state=$("$bin_dir/lazyaria" desktop status --json "$part" 2>/dev/null) || :
		case $state in *'"state": "not_installed"'*) ;; *) continue ;; esac
		printf '%s' "$q" >/dev/tty
		read -r answer </dev/tty || answer=n
		case ${answer:-n} in [yY]*) ;; *) continue ;; esac
		"$bin_dir/lazyaria" desktop install "$part" || warn "desktop setup did not finish; run \"lazyaria doctor\""
	done
}

uninstall() {
	receipt=$(receipt_file)
	if [ -z "${bin_dir_set:-}" ] && [ -f "$receipt" ]; then
		from=$(sed -n 's/.*"path": *"\(.*\)\/lazyaria".*/\1/p' "$receipt")
		[ -n "$from" ] && bin_dir=$from
	fi
	unit=${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user/lazyaria.service
	[ -f "$unit" ] && warn "a systemd user service is set up; run \"lazyaria service uninstall\" first"
	[ -e "$bin_dir/lazyaria" ] || warn "no lazyaria in $bin_dir"
	# Disconnect the browsers and the desktop first, while there is a binary to do it.
	[ -x "$bin_dir/lazyaria" ] && "$bin_dir/lazyaria" browser uninstall >/dev/null 2>&1 || true
	if [ -x "$bin_dir/lazyaria" ] && ! "$bin_dir/lazyaria" desktop uninstall >/dev/null 2>&1; then
		warn "the desktop entries may still be there; check the app list and the default handlers for magnet links"
	fi
	rm -f "$bin_dir/lazyaria" "$receipt" "$(data_dir)"/lazyaria*.crx "$(data_dir)/nm-host"
	if [ -L "$bin_dir/laria" ] && [ "$(readlink "$bin_dir/laria")" = lazyaria ]; then
		rm -f "$bin_dir/laria"
	fi
	say "Removed lazyaria from $bin_dir."
	say "Your settings, job list and logs are still in:"
	say "  ${XDG_CONFIG_HOME:-$HOME/.config}/lazyaria"
	say "  ${XDG_STATE_HOME:-$HOME/.local/state}/lazyaria"
	say "Delete those folders to remove them too."
}

main() {
	version=${LAZYARIA_VERSION:-}
	bin_dir=${LAZYARIA_BIN_DIR:-}
	[ -n "$bin_dir" ] && bin_dir_set=1
	laria=yes
	[ "${LAZYARIA_NO_LARIA:-}" = 1 ] && laria=no
	aria2=ask
	ytdlp=ask
	jsrt=ask
	action=install
	while [ $# -gt 0 ]; do
		case $1 in
		--version)
			[ $# -ge 2 ] || die "--version needs a value"
			version=$2
			shift
			;;
		--version=*) version=${1#*=} ;;
		--bin-dir)
			[ $# -ge 2 ] || die "--bin-dir needs a value"
			bin_dir=$2
			bin_dir_set=1
			shift
			;;
		--bin-dir=*)
			bin_dir=${1#*=}
			bin_dir_set=1
			;;
		--no-laria) laria=no ;;
		--with-aria2) aria2=yes ;;
		--no-aria2) aria2=no ;;
		--with-ytdlp) ytdlp=yes ;;
		--no-ytdlp) ytdlp=no ;;
		--js-runtime)
			[ $# -ge 2 ] || die "--js-runtime needs a value"
			jsrt=$2
			shift
			;;
		--js-runtime=*) jsrt=${1#*=} ;;
		--no-js-runtime) jsrt=none ;;
		--uninstall) action=uninstall ;;
		-h | --help)
			usage
			return 0
			;;
		*) die "unknown option $1 (see --help)" ;;
		esac
		shift
	done
	case $jsrt in
	ask | deno | node | quickjs | none) ;;
	*) die "--js-runtime takes deno, node, quickjs or none, not $jsrt" ;;
	esac
	[ -n "${HOME:-}" ] || die "HOME is not set"
	bin_dir=${bin_dir:-$HOME/.local/bin}
	if [ "$action" = uninstall ]; then
		uninstall
		return 0
	fi

	detect_platform
	has tar || die "tar is needed to unpack lazyaria"
	version=${version#v}
	base=${LAZYARIA_BASE_URL:-https://github.com/Pranjal-SB/lazyaria/releases}
	proto="=https"
	[ -n "${LAZYARIA_BASE_URL:-}" ] && proto="=http,https"
	if [ -n "$version" ]; then url=$base/download/v$version; else url=$base/latest/download; fi
	asset=lazyaria_${os}_${arch}.tar.gz

	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
	say "Downloading $asset ${version:+(v$version) }..."
	fetch "$url/$asset" "$tmp/$asset" || {
		[ $? -eq 4 ] || die "could not download $url/$asset"
		[ -z "$version" ] || die "lazyaria v$version is not published (nothing at $url/$asset). Releases: $base"
		die "no lazyaria release is published yet (nothing at $url/$asset). Releases: $base"
	}
	fetch "$url/checksums.txt" "$tmp/checksums.txt" || die "could not download $url/checksums.txt"
	want=$(awk -v f="$asset" '$2 == f { print $1 }' "$tmp/checksums.txt")
	[ -n "$want" ] || die "$asset is not listed in checksums.txt"
	got=$(sha256 "$tmp/$asset")
	[ "$got" = "$want" ] || die "checksum mismatch for $asset (got $got, want $want); nothing was installed"
	tar -xzf "$tmp/$asset" -C "$tmp" lazyaria || die "could not unpack $asset"
	# The browser extension file is optional: an older release has none.
	crx=
	if tar -xzf "$tmp/$asset" -C "$tmp" lazyaria.crx 2>/dev/null; then crx=$tmp/lazyaria.crx; fi

	mkdir -p "$bin_dir"
	old=
	[ -x "$bin_dir/lazyaria" ] && old=$("$bin_dir/lazyaria" version 2>/dev/null | cut -d' ' -f2) || true
	cp "$tmp/lazyaria" "$bin_dir/.lazyaria.new"
	chmod 755 "$bin_dir/.lazyaria.new"
	# A rename in the same folder is atomic, even over a running binary.
	mv -f "$bin_dir/.lazyaria.new" "$bin_dir/lazyaria"
	new=$("$bin_dir/lazyaria" version | cut -d' ' -f2)
	if [ -n "$old" ] && [ "$old" != "$new" ]; then
		say "Upgraded lazyaria $old to $new in $bin_dir."
	else
		say "Installed lazyaria $new in $bin_dir."
	fi

	if [ -n "$crx" ]; then
		# Kept under its version, where "browser install" looks first.
		mkdir -p "$(data_dir)"
		cp "$crx" "$(data_dir)/.lazyaria.crx.new"
		mv -f "$(data_dir)/.lazyaria.crx.new" "$(data_dir)/lazyaria-$new.crx"
	fi

	if [ "$laria" = yes ]; then
		if [ ! -e "$bin_dir/laria" ] && [ ! -L "$bin_dir/laria" ]; then
			ln -s lazyaria "$bin_dir/laria"
		elif [ "$(readlink "$bin_dir/laria" 2>/dev/null)" != lazyaria ]; then
			warn "$bin_dir/laria exists and is not ours, so it was left alone"
		fi
	fi

	receipt=$(receipt_file)
	mkdir -p "${receipt%/*}"
	esc=$(printf '%s' "$bin_dir/lazyaria" | sed 's/[\\"]/\\&/g')
	printf '{"source": "script", "path": "%s", "version": "%s"}\n' "$esc" "$new" >"$receipt"

	found=$(command -v lazyaria 2>/dev/null || true)
	case ":$PATH:" in
	*":$bin_dir:"*)
		if [ -n "$found" ] && [ "$found" != "$bin_dir/lazyaria" ]; then
			warn "$found comes first on your PATH, so \"lazyaria\" runs that one"
		fi
		;;
	*)
		say "$bin_dir is not on your PATH. Add this line to your shell's startup file:"
		say "  export PATH=\"$bin_dir:\$PATH\""
		;;
	esac

	ensure_aria2
	ensure_ytdlp
	# The runtime question comes up only when yt-dlp is there; naming a
	# runtime with --js-runtime installs it regardless.
	if [ "$jsrt" != ask ] || has yt-dlp; then ensure_js_runtime; fi
	offer_browsers
	offer_desktop
	say "Run \"lazyaria doctor\" to check the setup."
}

main "$@"
