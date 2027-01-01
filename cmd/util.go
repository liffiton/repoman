package cmd

import (
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/liffiton/repoman/internal/api"
	"github.com/liffiton/repoman/internal/config"
)

// requireAuth ensures the user is authenticated.
func requireAuth() error {
	if cfg.APIKey == "" {
		return errors.New("not authenticated. Run 'repoman auth' first")
	}
	return nil
}

// workspaceContext holds the context for a workspace-related command.
type workspaceContext struct {
	Wcfg    *config.WorkspaceConfig
	OrigDir string
	Repos   []api.Repo
}

// loadWorkspaceContext loads the workspace configuration, changes to the root directory,
// and fetches the assignment repositories.
func loadWorkspaceContext() (*workspaceContext, error) {
	if err := requireAuth(); err != nil {
		return nil, err
	}

	wcfg, err := config.LoadWorkspace()
	if err != nil {
		if os.IsNotExist(err) {
			return nil, errors.New("no workspace found. Run 'repoman init' first")
		}
		return nil, fmt.Errorf("failed to load workspace: %w", err)
	}

	origDir, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("failed to get current directory: %w", err)
	}

	if err := os.Chdir(wcfg.Root); err != nil {
		return nil, fmt.Errorf("failed to change to workspace root: %w", err)
	}

	client, err := api.NewClient(cfg.GetBaseURL(), cfg.APIKey)
	if err != nil {
		return nil, err
	}
	repos, err := client.GetAssignmentRepos(wcfg.AssignmentID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch repositories: %w", err)
	}

	return &workspaceContext{
		Wcfg:    wcfg,
		Repos:   repos,
		OrigDir: origDir,
	}, nil
}

// mapConcurrent applies fn to each item, running at most limit calls at a time, and
// returns the results in the order of items. It calls progress after each item is
// done; calls to progress never overlap.
func mapConcurrent[T, R any](limit int, items []T, fn func(T) R, progress func()) []R {
	results := make([]R, len(items))
	sem := make(chan struct{}, limit)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for i, item := range items {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			results[i] = fn(item)
			mu.Lock()
			defer mu.Unlock()
			progress()
		})
	}
	wg.Wait()
	return results
}
