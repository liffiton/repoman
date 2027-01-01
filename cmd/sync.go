package cmd

import (
	"fmt"

	"github.com/liffiton/repoman/internal/api"
	"github.com/liffiton/repoman/internal/git"
	"github.com/liffiton/repoman/internal/ui"
	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
)

// syncConcurrency is the maximum number of repositories to clone or pull at once.
const syncConcurrency = 6

var useHTTP bool

func init() {
	syncCmd.Flags().BoolVar(&useHTTP, "http", false, "Clone using the original HTTP(S) URLs instead of converting them to SSH")
	rootCmd.AddCommand(syncCmd)
}

var syncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Sync student repositories for the current assignment",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, err := loadWorkspaceContext()
		if err != nil {
			return err
		}

		ui.PrintHeader(fmt.Sprintf("Syncing repositories for %s", pterm.Bold.Sprintf("%s - %s", ctx.Wcfg.CourseName, ctx.Wcfg.AssignmentName)))
		if ctx.OrigDir != ctx.Wcfg.Root {
			ui.Dim.Printf("Workspace: %s\n", ctx.Wcfg.Root)
		}
		pterm.Println()

		if len(ctx.Repos) == 0 {
			fmt.Println("No student repositories found for this assignment.")
			return nil
		}

		bar, _ := ui.Progressbar.WithTotal(len(ctx.Repos)).Start()

		// Clone into the workspace root (the current directory) using the repo name.
		errs := mapConcurrent(syncConcurrency, ctx.Repos, func(r api.Repo) error {
			return git.Sync(r.URL, r.Name, useHTTP)
		}, func() { bar.Increment() })

		fmt.Println() // New line after progress bar

		failed := 0
		for i, err := range errs {
			if err != nil {
				ui.Error.Printf("Error syncing %s: %v\n", ctx.Repos[i].Name, err)
				failed++
			}
		}
		if failed > 0 {
			return fmt.Errorf("%d of %d repositories failed to sync", failed, len(ctx.Repos))
		}

		fmt.Println(ui.Success.Sprint("Sync complete. ") + fmt.Sprintf("%d repositories synced successfully.", len(ctx.Repos)))

		return nil
	},
}
