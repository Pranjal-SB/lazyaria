//go:build unix

package opener

import (
	"os/exec"
	"syscall"
)

// detach puts c in a new session, away from the terminal's hangup.
func detach(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
