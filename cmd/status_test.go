package cmd

import (
	"errors"
	"testing"
	"time"

	"github.com/liffiton/repoman/internal/git"
	"github.com/pterm/pterm"
)

func TestSortRepoStatusesByName(t *testing.T) {
	statuses := []git.RepoStatus{
		{Name: "Charlie", LastCommit: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
		{Name: "Alice", LastCommit: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)},
		{Name: "Bob", LastCommit: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)},
	}

	sortRepoStatuses(statuses, sortByName)

	want := []string{"Alice", "Bob", "Charlie"}
	for i, name := range want {
		if statuses[i].Name != name {
			t.Errorf("position %d: got %q, want %q", i, statuses[i].Name, name)
		}
	}
}

func TestSortRepoStatusesByDateOldestFirst(t *testing.T) {
	statuses := []git.RepoStatus{
		{Name: "Charlie", LastCommit: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)},
		{Name: "Alice", LastCommit: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)},
		{Name: "Bob", LastCommit: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
	}

	sortRepoStatuses(statuses, sortByDate)

	want := []string{"Bob", "Charlie", "Alice"}
	for i, name := range want {
		if statuses[i].Name != name {
			t.Errorf("position %d: got %q, want %q", i, statuses[i].Name, name)
		}
	}
}

func TestSortRepoStatusesByDateKeepsBadReposLast(t *testing.T) {
	statuses := []git.RepoStatus{
		{Name: "Missing", Missing: true},
		{Name: "Older", LastCommit: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
		{Name: "Error", Error: errors.New("failed")},
		{Name: "Newer", LastCommit: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)},
	}

	sortRepoStatuses(statuses, sortByDate)

	want := []string{"Older", "Newer", "Error", "Missing"}
	for i, name := range want {
		if statuses[i].Name != name {
			t.Errorf("position %d: got %q, want %q", i, statuses[i].Name, name)
		}
	}
}

func TestSortRepoStatusesByDateUsesNameAsTieBreaker(t *testing.T) {
	sameTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	statuses := []git.RepoStatus{
		{Name: "Charlie", LastCommit: sameTime},
		{Name: "Alice", LastCommit: sameTime},
	}

	sortRepoStatuses(statuses, sortByDate)

	want := []string{"Alice", "Charlie"}
	for i, name := range want {
		if statuses[i].Name != name {
			t.Errorf("position %d: got %q, want %q", i, statuses[i].Name, name)
		}
	}
}

func TestValidateSortField(t *testing.T) {
	for _, field := range []string{sortByName, sortByDate} {
		if err := validateSortField(field); err != nil {
			t.Errorf("validateSortField(%q) returned unexpected error: %v", field, err)
		}
	}

	if err := validateSortField("last-commit"); err == nil {
		t.Error("validateSortField(\"last-commit\") returned nil, want error")
	}
}

func TestStatusRow(t *testing.T) {
	tests := []struct {
		name      string
		wantLocal string
		wantSync  string
		status    git.RepoStatus
	}{
		{"empty", "Empty repo.", "-", git.RepoStatus{Branch: "main", Unborn: true}},
		{"not pulled", "Clean", "Not pulled", git.RepoStatus{Branch: "main", Unborn: true, CommitCount: 2}},
		{"diverged", "3 files modified", "Diverged (+1, -2)", git.RepoStatus{Branch: "main", CommitCount: 4, HasUpstream: true, Ahead: 1, Behind: 2, ModifiedFiles: 3}},
		{"stale", "Clean", "Synced (stale)", git.RepoStatus{Branch: "main", CommitCount: 2, HasUpstream: true, FetchErr: errors.New("failed")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			row := statusRow(&tt.status, 4)
			for i, want := range map[int]string{4: tt.wantLocal, 5: tt.wantSync} {
				if got := pterm.RemoveColorFromString(row[i]); got != want {
					t.Errorf("column %d: got %q, want %q", i, got, want)
				}
			}
		})
	}
}
