//go:build js && wasm

// Command lazyaria-web runs the terminal interface in a browser page
// against the simulated daemon, with no file or network behind it.
//
// The page sets globalThis.lazyariaTerm before the program starts: an
// xterm.js terminal with write(Uint8Array), cols and rows, created with
// convertEol: true. Without a TTY, Bubble Tea assumes the terminal maps \n
// to \r\n and does not emit the \r itself.
//
// Once the program runs, Go defines globalThis.lazyaria and dispatches a
// "lazyaria:ready" event on window:
//
//	load(featuresJSON)   replace every job with the feature list
//	beat(file, p)        show a section at progress p, 0 to 1
//	select(file)         switch to the job of a section and select it
//	input(data)          keys from the terminal (xterm's onData)
//	resize(cols, rows)   the terminal changed size
//	replay()             load the last features again, every job at its start
//
// Known limits: a lone ESC followed quickly by another key reads as
// Alt+key, and copying with y fails because there is no clipboard.
package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"syscall/js"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/Pranjal-SB/lazyaria/internal/config"
	"github.com/Pranjal-SB/lazyaria/internal/demo"
	"github.com/Pranjal-SB/lazyaria/internal/tui"
)

// input is what the page types, handed to the program as a reader.
type input struct {
	mu   sync.Mutex
	cond *sync.Cond
	buf  []byte
}

func newInput() *input {
	in := &input{}
	in.cond = sync.NewCond(&in.mu)
	return in
}

func (in *input) push(b []byte) {
	in.mu.Lock()
	in.buf = append(in.buf, b...)
	in.mu.Unlock()
	in.cond.Signal()
}

func (in *input) Read(p []byte) (int, error) {
	in.mu.Lock()
	defer in.mu.Unlock()
	for len(in.buf) == 0 {
		in.cond.Wait()
	}
	n := copy(p, in.buf)
	in.buf = in.buf[n:]
	return n, nil
}

// output draws the screen by handing bytes to the page's terminal.
type output struct{ term js.Value }

func (o output) Write(p []byte) (int, error) {
	a := js.Global().Get("Uint8Array").New(len(p))
	js.CopyBytesToJS(a, p)
	o.term.Call("write", a)
	return len(p), nil
}

func logError(err error) {
	js.Global().Get("console").Call("error", "lazyaria: "+err.Error())
}

func main() {
	ctx := context.Background()
	term := js.Global().Get("lazyariaTerm")
	if !term.Truthy() {
		logError(errors.New("globalThis.lazyariaTerm is not set"))
		return
	}
	sim := demo.New(time.Now)
	in := newInput()

	var mu sync.Mutex
	var features []demo.Feature
	load := func(fs []demo.Feature) {
		mu.Lock()
		features = fs
		mu.Unlock()
		sim.Load(fs)
	}

	// Defaults in memory: Load("") reads no file, and a nil env reads none.
	s, _, _, err := config.Load("", nil, nil, nil)
	if err != nil {
		panic(err)
	}
	s.UI.FirstRun = false

	// fn wraps f so a call with too few or wrongly typed arguments is logged
	// and ignored: a panic here would end the program for good.
	fn := func(name string, kinds []js.Type, f func(a []js.Value)) js.Func {
		return js.FuncOf(func(_ js.Value, a []js.Value) any {
			ok := len(a) >= len(kinds)
			for i := 0; ok && i < len(kinds); i++ {
				ok = a[i].Type() == kinds[i]
			}
			if !ok {
				logError(fmt.Errorf("%s: bad arguments", name))
				return nil
			}
			f(a)
			return nil
		})
	}
	str, num := js.TypeString, js.TypeNumber
	api := func(send func(tea.Msg)) {
		js.Global().Set("lazyaria", js.ValueOf(map[string]any{
			"load": fn("load", []js.Type{str}, func(a []js.Value) {
				fs, err := demo.LoadFeatures(strings.NewReader(a[0].String()))
				if err != nil {
					logError(err)
					return
				}
				load(fs)
			}),
			"beat": fn("beat", []js.Type{str, num}, func(a []js.Value) { sim.Beat(a[0].String(), a[1].Float()) }),
			"select": fn("select", []js.Type{str}, func(a []js.Value) {
				if id, ok := sim.JobID(a[0].String()); ok {
					go send(tui.SelectJob(id)) // Send blocks until the program runs
				}
			}),
			"input": fn("input", []js.Type{str}, func(a []js.Value) { in.push([]byte(a[0].String())) }),
			// A window size report in the input is how the program learns of a resize.
			"resize": fn("resize", []js.Type{num, num}, func(a []js.Value) {
				in.push(fmt.Appendf(nil, "\x1b[8;%d;%dt", a[1].Int(), a[0].Int()))
			}),
			"replay": fn("replay", nil, func([]js.Value) {
				mu.Lock()
				fs := features
				mu.Unlock()
				if fs != nil {
					sim.Load(fs)
				}
			}),
		}))
		js.Global().Get("window").Call("dispatchEvent", js.Global().Get("Event").New("lazyaria:ready"))
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go sim.Run(runCtx, 100*time.Millisecond)

	_, err = tui.Run(ctx, tui.Options{
		Settings: s,
		Prog:     "lazyaria",
		Dial:     func(context.Context) (tui.Daemon, error) { return sim, nil },
		Output:   output{term},
		Exec:     func(*exec.Cmd) error { return errors.New("no programs run in a browser") },
		OnStart:  api,
		Program: []tea.ProgramOption{
			tea.WithInput(in),
			tea.WithWindowSize(term.Get("cols").Int(), term.Get("rows").Int()),
			tea.WithColorProfile(colorprofile.TrueColor),
		},
	})
	if err != nil {
		logError(err)
	}
	js.Global().Delete("lazyaria")
	js.Global().Get("window").Call("dispatchEvent", js.Global().Get("Event").New("lazyaria:exit"))
}
