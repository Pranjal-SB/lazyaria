package cli

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/ipc"
)

// While the login service is set up, the daemon is down for a moment; a
// dial then would start an on-demand daemon that takes the service's lock.
func TestDialWaitsForServiceInstall(t *testing.T) {
	var mu sync.RWMutex
	release, installing := make(chan struct{}), make(chan struct{})
	start := startAtLogin(&mu, func(context.Context) error {
		close(installing)
		<-release
		return nil
	})
	dialed := make(chan struct{})
	dial := notWhileInstalling(&mu, func(context.Context) (*ipc.Client, error) {
		close(dialed)
		return nil, errors.New("no daemon in this test")
	})
	done := make(chan error)
	go func() { done <- start(context.Background()) }()
	<-installing
	go dial(context.Background())
	select {
	case <-dialed:
		t.Fatal("a dial ran while the service was being installed")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	select {
	case <-dialed:
	case <-time.After(5 * time.Second):
		t.Fatal("the dial never ran after the install")
	}
}

func TestStartAtLoginOffWithoutInstaller(t *testing.T) {
	if startAtLogin(&sync.RWMutex{}, nil) != nil {
		t.Fatal("start with login offered with no way to install it")
	}
}
