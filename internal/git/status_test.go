package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// cloneRepo clones src into a new directory and returns the clone's path.
func cloneRepo(t *testing.T, src string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "clone")
	if err := Clone(src, path, false); err != nil {
		t.Fatalf("failed to clone: %v", err)
	}
	configUser(t, path)
	return path
}

// checkStatus compares a status to want, ignoring LastCommit, HeadCommit, and UpstreamBranch.
func checkStatus(t *testing.T, got, want RepoStatus) { //nolint:gocritic // copies are fine in tests
	t.Helper()
	got.LastCommit = time.Time{}
	got.HeadCommit, got.UpstreamBranch = "", ""
	if got != want {
		t.Errorf("unexpected status:\n got %+v\nwant %+v", got, want)
	}
}

func TestGetRepoStatus(t *testing.T) {
	start := time.Now().Truncate(time.Second)
	src := newSourceRepo(t)
	path := cloneRepo(t, src)

	status := GetRepoStatus("repo", path, true)
	checkStatus(t, status, RepoStatus{Name: "repo", Branch: "main", CommitCount: 1, HasUpstream: true})
	if status.LastCommit.Before(start) || status.LastCommit.After(time.Now()) {
		t.Errorf("unexpected last commit time: %v", status.LastCommit)
	}

	if head, err := runLocal(path, "rev-parse", "HEAD"); err != nil || status.HeadCommit != strings.TrimSpace(head) {
		t.Errorf("HeadCommit = %q, want %q (error: %v)", status.HeadCommit, head, err)
	}
	if status.UpstreamBranch != "main" {
		t.Errorf("UpstreamBranch = %q, want %q", status.UpstreamBranch, "main")
	}

	// The remote gains two commits, which are only noticed after fetching.
	commitFile(t, src, "a.txt", "a")
	commitFile(t, src, "b.txt", "b")
	checkStatus(t, GetRepoStatus("repo", path, false),
		RepoStatus{Name: "repo", Branch: "main", CommitCount: 1, HasUpstream: true})
	checkStatus(t, GetRepoStatus("repo", path, true),
		RepoStatus{Name: "repo", Branch: "main", CommitCount: 3, HasUpstream: true, Behind: 2})

	// Diverged, with a modified file and an untracked one
	commitFile(t, path, "local.txt", "local")
	for _, name := range []string{"test.txt", "untracked file.txt"} {
		if err := os.WriteFile(filepath.Join(path, name), []byte("changed"), 0o600); err != nil {
			t.Fatalf("failed to write file: %v", err)
		}
	}
	checkStatus(t, GetRepoStatus("repo", path, true),
		RepoStatus{Name: "repo", Branch: "main", CommitCount: 4, HasUpstream: true, Ahead: 1, Behind: 2, ModifiedFiles: 2})
}

func TestGetRepoStatusNoUpstream(t *testing.T) {
	path := cloneRepo(t, newSourceRepo(t))

	runGit(t, path, "checkout", "-b", "local")
	checkStatus(t, GetRepoStatus("repo", path, true), RepoStatus{Name: "repo", Branch: "local", CommitCount: 1})

	runGit(t, path, "checkout", "--detach")
	checkStatus(t, GetRepoStatus("repo", path, true), RepoStatus{Name: "repo", Branch: "(detached)", CommitCount: 1})

	// The upstream is configured, but no longer exists.
	runGit(t, path, "checkout", "main")
	runGit(t, path, "update-ref", "-d", "refs/remotes/origin/main")
	checkStatus(t, GetRepoStatus("repo", path, false), RepoStatus{Name: "repo", Branch: "main", CommitCount: 1})
}

func TestGetRepoStatusEmpty(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	initRepo(t, src)
	path := cloneRepo(t, src)

	status := GetRepoStatus("repo", path, true)
	checkStatus(t, status, RepoStatus{Name: "repo", Branch: "main", Unborn: true})
	if !status.LastCommit.IsZero() {
		t.Errorf("expected no last commit time, got %v", status.LastCommit)
	}

	// The first commit is pushed after the empty repository was cloned.
	commitFile(t, src, "test.txt", "hello")
	checkStatus(t, GetRepoStatus("repo", path, true),
		RepoStatus{Name: "repo", Branch: "main", Unborn: true, CommitCount: 1})
}

func TestGetRepoStatusFetchFails(t *testing.T) {
	src := newSourceRepo(t)
	path := cloneRepo(t, src)
	if err := os.RemoveAll(src); err != nil {
		t.Fatalf("failed to remove source: %v", err)
	}

	status := GetRepoStatus("repo", path, true)
	if status.FetchErr == nil {
		t.Error("expected a fetch error, got nil")
	}
	status.FetchErr = nil
	checkStatus(t, status, RepoStatus{Name: "repo", Branch: "main", CommitCount: 1, HasUpstream: true})
}

func TestGetRepoStatusUnavailable(t *testing.T) {
	dir := t.TempDir()
	checkStatus(t, GetRepoStatus("repo", filepath.Join(dir, "missing"), true), RepoStatus{Name: "repo", Missing: true})

	// A directory that is not a git repository, even if it is inside one
	initRepo(t, dir)
	dir = filepath.Join(dir, "plain")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatalf("failed to create directory: %v", err)
	}
	if status := GetRepoStatus("repo", dir, false); status.Error == nil {
		t.Errorf("expected an error, got %+v", status)
	}
}
