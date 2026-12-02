//go:build windows || js

package ipc

import "net"

func peerUID(net.Conn) (int, error) { return -1, errNoDaemon }
