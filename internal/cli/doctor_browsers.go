package cli

import "github.com/Pranjal-SB/lazyaria/internal/browser"

// checkBrowsers is one row per detected browser. Only a half-done setup
// fails: a browser the user never connected is not a fault.
func checkBrowsers(e browser.Env) []checkDoc {
	var rows []checkDoc
	for _, s := range browser.StatusAll(e) {
		row := checkDoc{Check: "browser: " + s.Name, OK: s.State != browser.Broken, Detail: s.Detail, Fix: s.Fix,
			Idle: s.State != browser.Connected && s.State != browser.Broken}
		if s.State == browser.NotConnected && row.Fix == "" {
			row.Fix = "run `laria browser install`"
		}
		rows = append(rows, row)
	}
	return rows
}
