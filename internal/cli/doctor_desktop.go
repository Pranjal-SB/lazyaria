package cli

import (
	"github.com/Pranjal-SB/lazyaria/internal/browser"
	"github.com/Pranjal-SB/lazyaria/internal/desktop"
)

// checkDesktop is one row per desktop part. Only a broken install fails;
// a part the user never set up, or one another app still handles, is idle.
func checkDesktop(e browser.Env) []checkDoc {
	if !desktop.Supported(e) {
		return nil
	}
	var rows []checkDoc
	for _, s := range desktop.StatusAll(e) {
		row := checkDoc{Check: "desktop: " + s.Name, OK: s.State != desktop.Broken,
			Idle:   s.State == desktop.NotInstalled || s.State == desktop.NotDefault,
			Detail: s.Detail, Fix: s.Fix}
		if s.State == desktop.NotInstalled {
			row.Detail = "not set up (optional)"
		}
		rows = append(rows, row)
	}
	return rows
}
