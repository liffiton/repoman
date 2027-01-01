package git

import (
	"path/filepath"
	"testing"
)

func TestGetRepoStatus(t *testing.T) {
	tmpDir := t.TempDir()
	srcRepo := newSourceRepo(t)

	dest := filepath.Join(tmpDir, "dest")
	runGit(t, tmpDir, "clone", srcRepo, "dest")

	status := GetRepoStatus("dest", dest, true)
	if status.Error != nil {
		t.Errorf("unexpected error: %v", status.Error)
	}
	if status.Name != "dest" {
		t.Errorf("expected name dest, got %s", status.Name)
	}
	if status.Status != StatusClean {
		t.Errorf("expected status %s, got %s", StatusClean, status.Status)
	}
	if status.Branch != "main" {
		t.Errorf("expected branch main, got %s", status.Branch)
	}
	if status.SyncState != StateSynced {
		t.Errorf("expected sync state %s, got %s", StateSynced, status.SyncState)
	}
	if status.CommitCount != 1 {
		t.Errorf("expected 1 commit, got %d", status.CommitCount)
	}

	missing := GetRepoStatus("missing", filepath.Join(tmpDir, "missing"), true)
	if missing.Name != "missing" {
		t.Errorf("expected name missing, got %s", missing.Name)
	}
	if missing.Status != StatusMissing {
		t.Errorf("expected status %s, got %s", StatusMissing, missing.Status)
	}
}

func TestGetRepoStatusEmpty(t *testing.T) {
	repoPath := filepath.Join(t.TempDir(), "repo")
	initRepo(t, repoPath)

	status := GetRepoStatus("repo", repoPath, false)
	if status.Error != nil {
		t.Errorf("unexpected error: %v", status.Error)
	}
	if status.Branch != "main" {
		t.Errorf("expected branch main, got %s", status.Branch)
	}
	if status.Status != StatusEmpty {
		t.Errorf("expected status %q, got %q", StatusEmpty, status.Status)
	}
	if status.SyncState != "" {
		t.Errorf("expected no sync state, got %q", status.SyncState)
	}
	if status.CommitCount != 0 || !status.LastCommit.IsZero() {
		t.Errorf("expected no commits, got %d (last: %v)", status.CommitCount, status.LastCommit)
	}
}
