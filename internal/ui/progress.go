package ui

import (
	"os"

	"github.com/pterm/pterm"
)

// Progress is a progress bar that is only shown if stdout is a terminal.
type Progress struct {
	bar *pterm.ProgressbarPrinter // nil if not shown
}

// StartProgress starts a progress bar, with an optional title, that is complete after
// total steps. No bar is shown if total is not positive. Call Done when finished.
func StartProgress(total int, title string) *Progress {
	if !isTerminal || total <= 0 {
		return &Progress{}
	}
	bar, _ := pterm.DefaultProgressbar.
		WithWriter(os.Stdout). // the default is stderr, but isTerminal checks stdout
		WithBarStyle(Dim).
		WithBarFiller(".").
		WithBarFillerStyle(Dim).
		WithTotal(total).
		WithTitle(title).
		Start()
	return &Progress{bar: bar}
}

// Add advances the progress bar by n steps.
func (p *Progress) Add(n int) {
	if p.bar != nil {
		p.bar.Add(n)
	}
}

// Write advances the progress bar by len(b) steps, so that a Progress can be used as an
// io.Writer to track the bytes of a stream.
func (p *Progress) Write(b []byte) (int, error) {
	p.Add(len(b))
	return len(b), nil
}

// Done stops the progress bar, even if it is incomplete, which restores the cursor.
// If a bar was shown, it also prints a blank line to separate it from later output.
func (p *Progress) Done() {
	if p.bar != nil {
		_, _ = p.bar.Stop()
		pterm.Println()
	}
}
