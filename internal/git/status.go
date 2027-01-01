package git

import (
	"cmp"
	"fmt"
	"os"
	"time"
)

// RepoStatus contains the status of a repository.
type RepoStatus struct {
	Error       error
	LastCommit  time.Time
	Name        string
	Branch      string
	Status      string
	SyncState   string
	CommitCount int
}

const (
	// StatusClean indicates the working tree has no changes.
	StatusClean = "Clean"
	// StatusMissing indicates the repository directory does not exist.
	StatusMissing = "Missing"
	// StatusEmpty indicates the repository has no commits.
	StatusEmpty = "Empty repo."
	// StateSynced indicates the repository is up to date with the remote.
	StateSynced = "Synced"
)

// GetRepoStatus checks the repository at the given path, first fetching from its
// remote if fetch is true. Failures are reported in the returned status.
func GetRepoStatus(name, path string, fetch bool) RepoStatus {
	status := RepoStatus{Name: name}

	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			status.Status = StatusMissing
		} else {
			status.Error = fmt.Errorf("failed to access path: %w", err)
		}
		return status
	}

	var fetchErr error
	if fetch {
		fetchErr = Fetch(path)
	}

	status.Branch = GetBranch(path)

	var err error
	status.CommitCount, err = GetCommitCount(path)
	if err != nil {
		status.Error = fmt.Errorf("failed to get commit count: %w", err)
		return status
	}

	var syncErr, timeErr error
	if status.CommitCount == 0 {
		status.Status = StatusEmpty
	} else {
		status.Status, err = GetStatus(path)
		if err != nil {
			status.Error = err
			return status
		}
		status.SyncState, syncErr = GetSyncState(path)
		status.LastCommit, timeErr = GetLastCommitTime(path)
	}

	// Report only the first error, in order of importance.
	status.Error = cmp.Or(syncErr, fetchErr, timeErr)

	return status
}
