//go:build unix

package browser

import (
	"os/exec"
	"syscall"
)

// detach puts the browser in its own session, so it is not tied to our terminal.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
