package git

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// RepoStatus describes the state of a local repository.
// If Missing or Error is set, the repository could not be read and the fields describing
// its contents are not meaningful.
type RepoStatus struct {
	LastCommit     time.Time // author time of the latest commit; zero if there are none
	Error          error     // the status could not be determined
	FetchErr       error     // fetching failed, so information about the remote may be stale
	Name           string
	Branch         string // "(detached)" if no branch is checked out
	HeadCommit     string // hash of the checked-out commit; empty if Unborn
	UpstreamBranch string // name of the upstream branch on its remote, e.g., "main"; empty if unset
	CommitCount    int    // commits on all branches, including remote-tracking ones
	ModifiedFiles  int    // changed or untracked files
	Ahead          int    // commits not in the upstream branch
	Behind         int    // upstream commits not in the current branch
	Missing        bool   // the repository directory does not exist
	Unborn         bool   // the current branch has no commits yet
	HasUpstream    bool   // Ahead and Behind are known; false if the upstream is unset or gone
}

// GetRepoStatus checks the repository at the given path, first fetching from its
// remote if fetch is true. Failures are reported in the returned status.
func GetRepoStatus(name, path string, fetch bool) RepoStatus {
	status := RepoStatus{Name: name}

	exists, err := checkRepo(path)
	if err != nil {
		status.Error = err
		return status
	}
	if !exists {
		status.Missing = true
		return status
	}

	if fetch {
		status.FetchErr = Fetch(path)
	}

	out, err := runLocal(path, "status", "--porcelain=v2", "--branch")
	if err == nil {
		err = status.parsePorcelain(out)
	}
	if err != nil {
		status.Error = fmt.Errorf("failed to get status: %w", err)
		return status
	}

	status.CommitCount, status.LastCommit, err = commitSummary(path)
	if err != nil {
		status.Error = fmt.Errorf("failed to read commits: %w", err)
	}
	return status
}

// parsePorcelain fills in the status from the output of
// 'git status --porcelain=v2 --branch': "# <key> <value>" headers, then a line per file.
func (s *RepoStatus) parsePorcelain(out string) error {
	for line := range strings.Lines(out) {
		header, isHeader := strings.CutPrefix(line, "# ")
		if !isHeader {
			s.ModifiedFiles++
			continue
		}

		key, value, _ := strings.Cut(strings.TrimSpace(header), " ")
		switch key {
		case "branch.oid":
			s.Unborn = value == "(initial)"
			if !s.Unborn {
				s.HeadCommit = value
			}
		case "branch.head":
			s.Branch = value
		case "branch.upstream":
			_, s.UpstreamBranch, _ = strings.Cut(value, "/") // remove the remote's name
		case "branch.ab": // only present if both HEAD and the upstream have commits
			if _, err := fmt.Sscanf(value, "+%d -%d", &s.Ahead, &s.Behind); err != nil {
				return fmt.Errorf("unexpected ahead/behind counts %q: %w", value, err)
			}
			s.HasUpstream = true
		}
	}
	return nil
}

// commitSummary returns the number of commits in the repository and the time of the
// latest one, across all branches. The time is zero if there are no commits.
func commitSummary(path string) (count int, latest time.Time, err error) {
	// Prints one line per commit, latest first. Signatures would add extra lines if the
	// user has set log.showSignature.
	out, err := runLocal(path, "log", "--all", "--no-show-signature", "--format=%at")
	if err != nil || out == "" {
		return 0, time.Time{}, err
	}
	first, _, _ := strings.Cut(out, "\n")
	sec, err := strconv.ParseInt(first, 10, 64)
	if err != nil {
		return 0, time.Time{}, fmt.Errorf("failed to parse commit time: %w", err)
	}
	return strings.Count(out, "\n"), time.Unix(sec, 0), nil
}
