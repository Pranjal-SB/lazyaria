package ipc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Pranjal-SB/lazyaria/internal/config"
)

// ErrUnreachable means no daemon answered and none could be started. The
// CLI exits with code 3 on it.
var ErrUnreachable = errors.New("cannot reach the lazyaria daemon; run `lazyaria doctor`")

// errNotRunning is ErrUnreachable for a daemon that is simply not running
// while daemon.auto_start keeps clients from starting one.
type errNotRunning struct{}

func (errNotRunning) Error() string {
	return "cannot reach the lazyaria daemon: it is not running and daemon.auto_start is off; start it with `lazyaria daemon --detach`"
}

func (errNotRunning) Is(target error) bool { return target == ErrUnreachable }

const (
	startPoll    = 20 * time.Millisecond
	startTimeout = 3 * time.Second
)

// Connect dials the daemon. If none is running and autoStart is set, it
// runs `exe daemon --detach` and waits for the socket. Two clients racing
// here both start a daemon; the daemon lock lets only one of them live,
// and the other exits 0. A non-zero exit means the daemon could not start,
// and its stderr (say, how to install aria2) is passed on to the user.
//
// A daemon on its way out has already removed its socket but holds the
// lock until aria2 is down, so the one we start also exits 0. Then we
// start another, until one gets the lock or the time runs out.
func Connect(ctx context.Context, p config.Paths, autoStart bool, exe string) (*Client, error) {
	c, err := Dial(ctx, p)
	if err == nil {
		return c, nil
	}
	if _, foreign := errors.AsType[*ErrForeignDaemon](err); foreign {
		return nil, fmt.Errorf("%w (%w)", ErrUnreachable, err)
	}
	if !autoStart {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) {
			return nil, errNotRunning{}
		}
		return nil, fmt.Errorf("%w (%w)", ErrUnreachable, err)
	}
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	var stderr tailBuf
	var exited chan error
	tick := time.NewTicker(startPoll)
	defer tick.Stop()
	for {
		if exited == nil {
			var serr error
			if exited, serr = spawn(exe, &stderr); serr != nil {
				return nil, fmt.Errorf("%w (start daemon: %v)", ErrUnreachable, serr)
			}
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("%w (%v)", ErrUnreachable, err)
		case werr := <-exited:
			exited = nil // it lost the lock: spawn again after this dial
			if werr != nil {
				return nil, fmt.Errorf("%w: the daemon exited (%v): %s", ErrUnreachable, werr, stderr.String())
			}
		case <-tick.C:
		}
		if c, err = Dial(ctx, p); err == nil {
			return c, nil
		}
	}
}

// spawn starts `exe daemon --detach`; the channel gets its exit status.
func spawn(exe string, stderr *tailBuf) (chan error, error) {
	cmd := exec.Command(exe, "daemon", "--detach")
	cmd.Stderr = stderr
	cmd.WaitDelay = 100 * time.Millisecond // a detached daemon must not keep Wait open
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	return exited, nil
}

// tailBuf keeps the last 2 KiB written to it.
type tailBuf struct {
	mu sync.Mutex
	b  []byte
}

func (t *tailBuf) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if len(t.b) > 2048 {
		t.b = t.b[len(t.b)-2048:]
	}
	return len(p), nil
}

func (t *tailBuf) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.b))
}
