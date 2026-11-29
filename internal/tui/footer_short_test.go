package tui

import (
	"strings"
	"testing"
)

// The screen is as high as the terminal, however short.
func TestViewHeightShortTerminals(t *testing.T) {
	for _, w := range []int{40, 80} {
		for h := 6; h <= 12; h++ {
			m := mixedModel(t, w, h)
			if got := strings.Count(m.View().Content, "\n") + 1; got != h {
				t.Errorf("%dx%d: the screen is %d lines", w, h, got)
			}
		}
	}
}
