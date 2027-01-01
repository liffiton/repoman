// Package ui provides common UI components and styles for the Repoman CLI.
package ui

import (
	"os"

	"github.com/pterm/pterm"
	"golang.org/x/term"
)

// isTerminal is whether stdout is a terminal that can show animations and styled text,
// as opposed to, e.g., a file or a pipe.
var isTerminal = term.IsTerminal(int(os.Stdout.Fd())) && os.Getenv("TERM") != "dumb" //#nosec G115

var (
	// Success is the style for success messages
	Success = pterm.NewRGB(80, 180, 40)

	// Warning is the style for warnings
	Warning = pterm.Warning

	// Error is the style for error messages
	Error = pterm.Error

	// Info is the style for info messages
	Info = pterm.NewRGB(80, 180, 200)

	// Dim is the style for secondary/dimmed text
	Dim = pterm.FgGray.ToStyle()
)

// Setup prepares for output to stdout, disabling color if it is not a terminal.
// It must be called before printing anything.
func Setup() {
	if !isTerminal {
		pterm.DisableColor()
	}
}

// Link returns text as a clickable link to url, using the OSC 8 escape sequence. It
// returns the plain text if url is empty or stdout is not a terminal. Terminals that do
// not support links show only the text.
func Link(url, text string) string {
	if !isTerminal || url == "" {
		return text
	}
	// pterm only recognizes links without parameters (between the semicolons) when
	// measuring the width of text.
	return "\x1b]8;;" + url + "\x1b\\" + text + "\x1b]8;;\x1b\\"
}

// PrintHeader prints a header at the start of the program
func PrintHeader(title string) {
	RepomanTitle := pterm.NewRGB(60, 140, 250)
	RepomanTitle.Print("Repoman: ")
	pterm.Println(title)
}
