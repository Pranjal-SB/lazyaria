//go:build unix

package opener

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// Launch starts the command in its own session, so closing the terminal
// does not take it down.
func TestLaunchNewSession(t *testing.T) {
	if _, err := os.Stat("/proc/self/stat"); err != nil {
		t.Skip("no /proc here")
	}
	// exits 0 only when the shell leads its own session
	c := exec.Command("sh", "-c", `read -r pid comm st ppid pgrp sid rest < /proc/$$/stat; [ "$sid" = "$$" ]`)
	if err := Launch(c); err != nil {
		t.Fatalf("not in a new session: %v", err)
	}
	if c.SysProcAttr == nil || !c.SysProcAttr.Setsid {
		t.Fatal("Setsid not set")
	}
}

func TestLaunchReportsEarlyFailure(t *testing.T) {
	if err := Launch(exec.Command("sh", "-c", "exit 3")); err == nil {
		t.Fatal("no error for a command that failed at once")
	}
	if err := Launch(exec.Command("/nonexistent/opener")); err == nil {
		t.Fatal("no error for a missing command")
	}
}

// An opener still running after launchWait counts as started and is
// left to run.
func TestLaunchLeavesLongRunnerRunning(t *testing.T) {
	c := exec.Command("sleep", "30")
	start := time.Now()
	if err := Launch(c); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d < launchWait || d > launchWait+time.Second {
		t.Fatalf("returned after %v, want about %v", d, launchWait)
	}
	if err := c.Process.Signal(syscall.Signal(0)); err != nil {
		t.Fatalf("the command is not running: %v", err)
	}
	c.Process.Kill()
}
