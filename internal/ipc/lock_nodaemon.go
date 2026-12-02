//go:build windows || js

package ipc

import (
	"errors"
	"os"
)

var errNoDaemon = errors.New("not supported on this platform")

func dirIsPrivate(os.FileInfo) bool { return true }

func takeLock(string) (*Lock, error) { return nil, errNoDaemon }
