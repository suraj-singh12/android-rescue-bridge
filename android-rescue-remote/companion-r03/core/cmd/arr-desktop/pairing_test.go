package main

import (
	"strings"
	"testing"
)

// The terminal shows the TLS-derived comparison once, labelled as a visual
// check, and never asks for it to be typed (A1-03).
func TestComparisonTextIsAVisualCheck(t *testing.T) {
	s := comparisonText("482 913")
	for _, want := range []string{"Do these match?  482 913", "Visual check only", "never type it", "Trust Mac", "Deny"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in %q", want, s)
		}
	}
	if strings.Contains(strings.ToLower(s), "enter") || strings.Contains(strings.ToLower(s), "pairing code") {
		t.Errorf("comparison must not ask for input: %q", s)
	}
}
