// Package cmd provides the entry point for the repoman CLI.
package cmd

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/liffiton/repoman/internal/api"
	"github.com/liffiton/repoman/internal/git"
	"github.com/liffiton/repoman/internal/ui"
	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
)

const (
	sortByName = "name"
	sortByDate = "date"
)

// statusConcurrency is the maximum number of repositories to check at once.
const statusConcurrency = 20

var (
	noFetch    bool
	statusSort string
)

func init() {
	statusCmd.Flags().BoolVarP(&noFetch, "no-fetch", "n", false, "Do not fetch from remote")
	statusCmd.Flags().StringVarP(&statusSort, "sort", "s", sortByName, "Sort by \"name\" or \"date\" (oldest first)")
	rootCmd.AddCommand(statusCmd)
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show status of all student repositories in the workspace",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := validateSortField(statusSort); err != nil {
			return err
		}

		ctx, err := loadWorkspaceContext()
		if err != nil {
			return err
		}

		ui.PrintHeader("Status for " + pterm.Bold.Sprintf("%s - %s", ctx.Wcfg.CourseName, ctx.Wcfg.AssignmentName))
		if ctx.OrigDir != ctx.Wcfg.Root {
			ui.Dim.Printf("Workspace: %s\n", ctx.Wcfg.Root)
		}
		pterm.Println()

		progress := ui.StartProgress(len(ctx.Repos), "Checking status")

		repoStatuses := mapConcurrent(statusConcurrency, ctx.Repos, func(r api.Repo) git.RepoStatus {
			return git.GetRepoStatus(r.Name, r.Name, !noFetch)
		}, func() { progress.Add(1) })
		progress.Done()

		sortRepoStatuses(repoStatuses, statusSort)

		maxCommits := 0
		for _, s := range repoStatuses {
			maxCommits = max(maxCommits, s.CommitCount)
		}

		repos := make(map[string]api.Repo, len(ctx.Repos))
		for _, r := range ctx.Repos {
			repos[r.Name] = r
		}

		results := make([][]string, len(repoStatuses)+1)
		results[0] = []string{"STUDENT/REPO", "BRANCH", "COMMITS", "LAST COMMIT", "LOCAL STATUS", "SYNC STATE"}

		for i := range repoStatuses {
			results[i+1] = statusRow(&repoStatuses[i], repos[repoStatuses[i].Name], maxCommits)
		}

		_ = pterm.DefaultTable.WithHasHeader().WithData(results).Render()

		for _, s := range repoStatuses {
			if s.FetchErr != nil {
				ui.Warning.Printf("Could not fetch %s: %v\n", s.Name, s.FetchErr)
			}
			if s.Error != nil {
				ui.Error.Printf("Could not check %s: %v\n", s.Name, s.Error)
			}
		}

		return nil
	},
}

func validateSortField(field string) error {
	if field != sortByName && field != sortByDate {
		return fmt.Errorf("invalid sort field %q: must be %q or %q", field, sortByName, sortByDate)
	}
	return nil
}

// sortRepoStatuses orders repositories by the requested field. Repositories that
// are missing or failed to check are always placed at the bottom.
func sortRepoStatuses(statuses []git.RepoStatus, sortBy string) {
	sort.SliceStable(statuses, func(i, j int) bool {
		iBad := isBadStatus(&statuses[i])
		jBad := isBadStatus(&statuses[j])
		if iBad != jBad {
			return !iBad
		}
		if sortBy == sortByDate && !statuses[i].LastCommit.Equal(statuses[j].LastCommit) {
			return statuses[i].LastCommit.Before(statuses[j].LastCommit)
		}
		return statuses[i].Name < statuses[j].Name
	})
}

func isBadStatus(status *git.RepoStatus) bool {
	return status.Missing || status.Error != nil
}

func dimPlaceholder(width ...int) string {
	dash := "-"
	if len(width) > 0 {
		dash = fmt.Sprintf("%*s", width[0], "-")
	}
	return pterm.NewRGB(105, 105, 105).Sprintf("%s", dash)
}

// statusRow returns the cells of a repository's row in the status table.
func statusRow(s *git.RepoStatus, repo api.Repo, maxCommits int) []string {
	name := ui.Link(repo.WebURL(), s.Name)
	if isBadStatus(s) {
		label := "Error"
		if s.Missing {
			label = "Missing"
		}
		return []string{name, dimPlaceholder(), dimPlaceholder(7), dimPlaceholder(), pterm.Red(label), dimPlaceholder()}
	}
	return []string{
		name,
		s.Branch,
		formatCommitCount(s.CommitCount, maxCommits),
		formatCommitTime(s.LastCommit),
		formatLocalStatus(s),
		formatSyncState(s, repo),
	}
}

func formatLocalStatus(s *git.RepoStatus) string {
	switch {
	case s.CommitCount == 0:
		return "Empty repo."
	case s.ModifiedFiles > 0:
		return pterm.Yellow(fmt.Sprintf("%d files modified", s.ModifiedFiles))
	default:
		return pterm.Green("Clean")
	}
}

func formatSyncState(s *git.RepoStatus, repo api.Repo) string {
	var state string
	switch {
	case s.CommitCount == 0:
		state = dimPlaceholder()
	case s.Unborn:
		// Commits have been fetched, but none are in the local branch: typically, the
		// repository was still empty when it was cloned.
		state = pterm.Red("Not pulled")
	case !s.HasUpstream:
		state = pterm.Yellow("No upstream")
	case s.Ahead > 0 && s.Behind > 0:
		state = pterm.Magenta(fmt.Sprintf("Diverged (+%d, -%d)", s.Ahead, s.Behind))
	case s.Ahead > 0:
		state = pterm.Blue(fmt.Sprintf("Ahead (+%d)", s.Ahead))
	case s.Behind > 0:
		// Link to the changes that have not been pulled. (This would not work for a
		// diverged branch, as the web page knows nothing of the local commits.)
		state = ui.Link(repo.CompareURL(s.HeadCommit, s.UpstreamBranch), pterm.Red(fmt.Sprintf("Behind (-%d)", s.Behind)))
	default:
		state = pterm.Green("Synced")
	}

	if s.FetchErr != nil {
		state += pterm.Yellow(" (stale)")
	}
	return state
}

func formatCommitCount(count, maxCommits int) string {
	// right align ...
	formatted := fmt.Sprintf("%7d", count)
	// ... and color based on # commits compared to max (few commits: darkish orange)
	if count == 0 {
		return pterm.NewRGB(230, 80, 80).Sprintf("%s", formatted)
	}
	t := math.Log(float64(count)+0.1) / math.Log(float64(maxCommits)+0.1)
	r := uint8(math.Round(250 + (220-250)*t))
	g := uint8(math.Round(100 + (240-100)*t))
	b := uint8(math.Round(0 + (240-0)*t))
	return pterm.NewRGB(r, g, b).Sprintf("%s", formatted)
}

func formatCommitTime(t time.Time) string {
	if t.IsZero() {
		return dimPlaceholder()
	}
	local := t.Local()
	now := time.Now().Local()

	dateStr := ""
	if local.Year() == now.Year() && local.YearDay() == now.YearDay() {
		dateStr = "today     "
	} else if yesterday := now.AddDate(0, 0, -1); local.Year() == yesterday.Year() && local.YearDay() == yesterday.YearDay() {
		dateStr = "yesterday "
	} else {
		dateStr = local.Format("2006-01-02")
	}

	return fmt.Sprintf("%s %s", dateStr, local.Format("15:04"))
}
