package ui

import (
	"testing"

	"github.com/pterm/pterm"
)

func TestLink(t *testing.T) {
	defer func(orig bool) { isTerminal = orig }(isTerminal)

	isTerminal = true
	got := Link("https://example.com", "text")
	if want := "\x1b]8;;https://example.com\x1b\\text\x1b]8;;\x1b\\"; got != want {
		t.Errorf("Link() = %q, want %q", got, want)
	}
	// Tables are only aligned if pterm can tell which part of a link is visible.
	if visible := pterm.RemoveColorFromString(got); visible != "text" {
		t.Errorf("visible text = %q, want %q", visible, "text")
	}
	if got := Link("", "text"); got != "text" {
		t.Errorf("Link() without a URL = %q, want plain text", got)
	}

	isTerminal = false
	if got := Link("https://example.com", "text"); got != "text" {
		t.Errorf("Link() without a terminal = %q, want plain text", got)
	}
}
