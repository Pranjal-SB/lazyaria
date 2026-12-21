package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func writeUnit(t *testing.T) {
	t.Helper()
	dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "systemd", "user")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "lazyaria.service"), []byte("[Service]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// sleeper starts a stand-in daemon process and reaps it, so it is gone
// (not a zombie) once killed.
func sleeper(t *testing.T) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go cmd.Wait()
	t.Cleanup(func() { cmd.Process.Kill() })
	return cmd
}

func TestDaemonStopNotRunning(t *testing.T) {
	isolate(t)
	code, out, errOut := run(t, Daemon, "", "stop")
	if code != 0 || out != "daemon is not running\n" {
		t.Fatalf("exit %d, out %q, err %q", code, out, errOut)
	}
}

func TestDaemonStopRefusedUnderSystemd(t *testing.T) {
	f := startFake(t)
	writeUnit(t)
	stubSystemctl(t)
	code, _, errOut := run(t, Daemon, "", "stop")
	if code != 4 || !strings.Contains(errOut, "lazyaria runs as a systemd user service; stop it with: systemctl --user stop lazyaria") {
		t.Fatalf("exit %d, err %q", code, errOut)
	}
	if f.stops != 0 {
		t.Fatalf("Stop called %d times", f.stops)
	}
}

func TestDaemonStopIgnoresMissingSystemctl(t *testing.T) {
	f := startFake(t)
	writeUnit(t)
	cmd := sleeper(t)
	f.pid = cmd.Process.Pid
	f.stop = func() { cmd.Process.Kill() }
	t.Setenv("PATH", t.TempDir()) // no systemctl, and no real tools
	code, out, errOut := run(t, Daemon, "", "stop")
	if code != 0 || out != "daemon stopped\n" {
		t.Fatalf("exit %d, out %q, err %q", code, out, errOut)
	}
}

func TestDaemonStopWaitsForExit(t *testing.T) {
	f := startFake(t)
	cmd := sleeper(t)
	f.pid = cmd.Process.Pid
	f.stop = func() { time.AfterFunc(300*time.Millisecond, func() { cmd.Process.Kill() }) }
	code, out, errOut := run(t, Daemon, "", "stop")
	if code != 0 || out != "daemon stopped\n" {
		t.Fatalf("exit %d, out %q, err %q", code, out, errOut)
	}
	if syscall.Kill(cmd.Process.Pid, 0) == nil {
		t.Fatal("process still alive")
	}
}

func TestDaemonStopHelp(t *testing.T) {
	isolate(t)
	if code, _, _ := run(t, Daemon, "", "stop", "-h"); code != 0 {
		t.Fatalf("exit %d, want 0", code)
	}
	if code, _, _ := run(t, Daemon, "", "stop", "x"); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}

func TestDaemonStopUnreachableIsNotNotRunning(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory modes")
	}
	p := isolate(t)
	dir := filepath.Dir(p.Socket)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o700) })
	code, out, errOut := run(t, Daemon, "", "stop")
	if code != 3 || out != "" || !strings.Contains(errOut, "permission denied") {
		t.Fatalf("exit %d, out %q, err %q", code, out, errOut)
	}
}
