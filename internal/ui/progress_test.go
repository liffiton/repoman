package ui

import "testing"

func TestStartProgressShown(t *testing.T) {
	defer func(orig bool) { isTerminal = orig }(isTerminal)

	tests := []struct {
		name     string
		total    int
		terminal bool
		want     bool
	}{
		{"terminal", 2, true, true},
		{"not a terminal", 2, false, false},
		{"nothing to do", 0, true, false},
		{"unknown total", -1, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isTerminal = tt.terminal
			p := StartProgress(tt.total, "")
			if got := p.bar != nil; got != tt.want {
				t.Errorf("bar shown = %v, want %v", got, tt.want)
			}
			p.Add(1)
			p.Done()
		})
	}
}
