# Records docs/demo.gif: a short tour of the terminal interface.
#
#   vhs docs/demo.tape    (from the repository root; needs go, aria2c and python3)
#
# Everything runs in a throwaway HOME and XDG dirs under a temporary
# folder, against files served from 127.0.0.1, so your own config,
# downloads and daemon are never touched.

Output docs/demo.gif

Set Shell bash
Set FontSize 14
Set Width 1000
Set Height 560
Set Padding 12
Set Framerate 12
Set TypingSpeed 60ms

Hide
Type "export D=$(mktemp -d) && mkdir -p $D/bin $D/srv $D/dl $D/cfg/lazyaria $D/data $D/state && mkdir -m 700 $D/run" Enter
Type "go build -o $D/bin/lazyaria . && export PATH=$D/bin:$PATH HOME=$D XDG_CONFIG_HOME=$D/cfg XDG_DATA_HOME=$D/data XDG_STATE_HOME=$D/state XDG_RUNTIME_DIR=$D/run" Enter
Type `printf '[downloads]\ndir = "%s/dl"\nfile_allocation = "none"\n[limits]\nglobal_down = "6M"\n[ui]\nfirst_run = false\n' $D > $D/cfg/lazyaria/config.toml` Enter
# Sparse files: big enough to stay downloading through the recording.
Type "truncate -s 600M $D/srv/debian-13-amd64.iso $D/srv/fedora-43-x86_64.iso && truncate -s 3M $D/srv/release-notes.pdf && truncate -s 900M $D/srv/ubuntu-24.04-desktop.iso" Enter
Type "(cd $D/srv && exec python3 -m http.server 8765 --bind 127.0.0.1 >/dev/null 2>&1 &)" Enter
Sleep 1s
Type "lazyaria add http://127.0.0.1:8765/release-notes.pdf http://127.0.0.1:8765/debian-13-amd64.iso >/dev/null && lazyaria add --paused http://127.0.0.1:8765/fedora-43-x86_64.iso >/dev/null" Enter
Sleep 2s
Type "clear" Enter
Show

Type "lazyaria"
Sleep 400ms
Enter
Sleep 3s

# Add a download through the form.
Type "a"
Sleep 800ms
Type "http://127.0.0.1:8765/ubuntu-24.04-desktop.iso"
Sleep 600ms
Enter
Sleep 3s

# Give the selected download its own speed limit.
Type "l"
Sleep 1s
Type "2M"
Sleep 500ms
Enter
Sleep 2.5s

# The other tabs.
Type "2"
Sleep 1.5s
Type "3"
Sleep 1.5s
Type "1"
Sleep 1s

# Search by name.
Type "/"
Sleep 500ms
Type "debian"
Sleep 2s
Escape
Sleep 1s

# The settings screen.
Type ","
Sleep 1.5s
Type "jjjj"
Sleep 1.5s
Escape
Sleep 1s

Type "q"
Sleep 2.5s

Hide
Type "pkill -f $D; pkill -f 'http.server 8765'; rm -rf $D" Enter
Sleep 1s
