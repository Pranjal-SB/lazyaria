package browser

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// Env is everything setup reads from the machine, so tests can fake it.
type Env struct {
	Getenv   func(string) string
	LookPath func(string) (string, error)
	GOOS     string
}

// EnvFromOS is the real machine.
func EnvFromOS() Env {
	return Env{Getenv: os.Getenv, LookPath: exec.LookPath, GOOS: runtime.GOOS}
}

func (e Env) home() string { return e.Getenv("HOME") }

func (e Env) configHome() string {
	if d := e.Getenv("XDG_CONFIG_HOME"); d != "" {
		return d
	}
	return filepath.Join(e.home(), ".config")
}

// DataDir is where lazyaria keeps the wrapper and the extension files:
// $XDG_DATA_HOME/lazyaria.
func DataDir(e Env) string {
	d := e.Getenv("XDG_DATA_HOME")
	if d == "" {
		d = filepath.Join(e.home(), ".local", "share")
	}
	return filepath.Join(d, "lazyaria")
}

// WrapperPath is the script the browser starts as the native host.
func WrapperPath(e Env) string { return filepath.Join(DataDir(e), "nm-host") }

// CRXPath is the extension file the External Extensions files point at.
func CRXPath(e Env) string { return filepath.Join(DataDir(e), "lazyaria.crx") }

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
