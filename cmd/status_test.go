package cmd

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/liffiton/repoman/internal/api"
	"github.com/liffiton/repoman/internal/git"
	"github.com/pterm/pterm"
)

func TestSortRepoStatuses(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 1, d, 0, 0, 0, 0, time.UTC) }
	tests := []struct {
		name     string
		sortBy   string
		statuses []git.RepoStatus
		want     []string
	}{
		{
			"by name", sortByName,
			[]git.RepoStatus{{Name: "C", LastCommit: day(1)}, {Name: "A", LastCommit: day(3)}, {Name: "B", LastCommit: day(2)}},
			[]string{"A", "B", "C"},
		},
		{
			"by date, oldest first", sortByDate,
			[]git.RepoStatus{{Name: "C", LastCommit: day(2)}, {Name: "A", LastCommit: day(3)}, {Name: "B", LastCommit: day(1)}},
			[]string{"B", "C", "A"},
		},
		{
			"missing and failed last", sortByDate,
			[]git.RepoStatus{
				{Name: "Missing", Missing: true},
				{Name: "Older", LastCommit: day(1)},
				{Name: "Error", Error: errors.New("failed")},
				{Name: "Newer", LastCommit: day(2)},
			},
			[]string{"Older", "Newer", "Error", "Missing"},
		},
		{
			"equal dates by name", sortByDate,
			[]git.RepoStatus{{Name: "B", LastCommit: day(1)}, {Name: "A", LastCommit: day(1)}},
			[]string{"A", "B"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sortRepoStatuses(tt.statuses, tt.sortBy)
			var got []string
			for i := range tt.statuses {
				got = append(got, tt.statuses[i].Name)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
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
		{"error", "Error", "-", git.RepoStatus{Error: errors.New("line 1\nline 2")}},
		{"stale", "Clean", "Synced (stale)", git.RepoStatus{Branch: "main", CommitCount: 2, HasUpstream: true, FetchErr: errors.New("failed")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			row := statusRow(&tt.status, api.Repo{}, 4)
			for i, want := range map[int]string{4: tt.wantLocal, 5: tt.wantSync} {
				if got := pterm.RemoveColorFromString(row[i]); got != want {
					t.Errorf("column %d: got %q, want %q", i, got, want)
				}
			}
		})
	}
}
