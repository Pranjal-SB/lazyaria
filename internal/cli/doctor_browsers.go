package cli

import (
	"strings"

	"github.com/Pranjal-SB/lazyaria/internal/browser"
)

// checkBrowsers is one row per detected browser. Only a half-done setup
// fails: a browser the user never connected is not a fault. With none found
// there is one neutral row saying so, so the absence is not silent.
func checkBrowsers(e browser.Env) []checkDoc {
	var rows []checkDoc
	status := browser.StatusAll(e)
	if len(status) == 0 {
		names := make([]string, len(browser.Known))
		for i, b := range browser.Known {
			names[i] = b.Name
		}
		return []checkDoc{{Check: "browser capture", OK: true, Idle: true,
			Detail: "no supported browser found (looked for: " + strings.Join(names, ", ") + ")",
			Hint:   "supported browsers: " + browser.DocsURL}}
	}
	for _, s := range status {
		row := checkDoc{Check: "browser: " + s.Name, OK: s.State != browser.Broken, Detail: s.Detail, Fix: s.Fix,
			Idle: s.State != browser.Connected && s.State != browser.Broken}
		if s.State == browser.NotConnected && row.Fix == "" {
			row.Fix = "run `laria browser install`"
		}
		rows = append(rows, row)
	}
	return rows
}
