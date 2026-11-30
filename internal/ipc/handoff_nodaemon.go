//go:build windows || js

package ipc

import "net"

func Handoff(net.Listener, *Lock) (listenFD, lockFD int, err error) { return 0, 0, errNoDaemon }

func KeepOnExec(...int) error { return errNoDaemon }

func Adopt(int, int) (net.Listener, *Lock, error) { return nil, nil, errNoDaemon }
