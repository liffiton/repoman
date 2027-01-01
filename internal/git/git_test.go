package git

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// runGit runs a git command in dir, failing the test if it fails.
func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git command failed: %v (output: %s)", err, string(output))
	}
}

// initRepo creates an empty repository at path.
func initRepo(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o750); err != nil {
		t.Fatalf("failed to create repo dir: %v", err)
	}
	runGit(t, path, "init", "-b", "main")
	runGit(t, path, "config", "user.email", "test@example.com")
	runGit(t, path, "config", "user.name", "Test User")
}

// commitFile writes a file in the repository at path and commits it.
func commitFile(t *testing.T, path, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(path, name), []byte(content), 0o600); err != nil {
		t.Fatalf("failed to write file: %v", err)
	}
	runGit(t, path, "add", name)
	runGit(t, path, "commit", "-m", "add "+name)
}

// newSourceRepo creates a repository with one commit and returns its path.
func newSourceRepo(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "src")
	initRepo(t, path)
	commitFile(t, path, "test.txt", "hello")
	return path
}

// shorten sets a timeout variable for the duration of the test.
func shorten(t *testing.T, timeout *time.Duration, d time.Duration) {
	t.Helper()
	orig := *timeout
	*timeout = d
	t.Cleanup(func() { *timeout = orig })
}

func TestSync(t *testing.T) {
	tmpDir := t.TempDir()
	srcRepo := newSourceRepo(t)

	destRepo := filepath.Join(tmpDir, "dest")

	// First Sync (Clone)
	if err := Sync(srcRepo, destRepo, false); err != nil {
		t.Fatalf("First Sync (Clone) failed: %v", err)
	}

	if _, err := os.Stat(filepath.Join(destRepo, "test.txt")); err != nil {
		t.Errorf("cloned repo missing test.txt: %v", err)
	}

	// Second Sync (Pull)
	commitFile(t, srcRepo, "test2.txt", "world")

	if err := Sync(srcRepo, destRepo, false); err != nil {
		t.Fatalf("Second Sync (Pull) failed: %v", err)
	}

	if _, err := os.Stat(filepath.Join(destRepo, "test2.txt")); err != nil {
		t.Errorf("pulled repo missing test2.txt: %v", err)
	}
}

func TestValidateURL(t *testing.T) {
	tests := []struct {
		url     string
		wantErr bool
	}{
		{"https://github.com/user/repo", false},
		{"git@github.com:user/repo.git", false},
		{"https://github.com/user/repo --option", true},
		{"-o github.com/user/repo", true},
		{"ssh://git@github.com/user/repo", false},
	}

	for _, tt := range tests {
		err := validateURL(tt.url)
		if (err != nil) != tt.wantErr {
			t.Errorf("validateURL(%q) error = %v, wantErr %v", tt.url, err, tt.wantErr)
		}
	}
}

func TestURLConversion(t *testing.T) {
	tests := []struct {
		url      string
		wantSSH  string
		wantHTTP string
	}{
		{
			url:      "https://github.com/user/repo",
			wantSSH:  "git@github.com:user/repo.git",
			wantHTTP: "https://github.com/user/repo",
		},
		{
			url:      "https://github.com/user/repo.git",
			wantSSH:  "git@github.com:user/repo.git",
			wantHTTP: "https://github.com/user/repo.git",
		},
		{
			url:      "git@github.com:user/repo.git",
			wantSSH:  "git@github.com:user/repo.git",
			wantHTTP: "https://github.com/user/repo",
		},
		{
			url:      "ssh://git@github.com/user/repo.git",
			wantSSH:  "ssh://git@github.com/user/repo.git",
			wantHTTP: "https://github.com/user/repo",
		},
	}

	for _, tt := range tests {
		if got := ToSSH(tt.url); got != tt.wantSSH {
			t.Errorf("ToSSH(%q) = %q, want %q", tt.url, got, tt.wantSSH)
		}
		if got := ToHTTP(tt.url); got != tt.wantHTTP {
			t.Errorf("ToHTTP(%q) = %q, want %q", tt.url, got, tt.wantHTTP)
		}
	}
}

func TestGetLastCommitTime(t *testing.T) {
	repoPath := filepath.Join(t.TempDir(), "repo")
	initRepo(t, repoPath)

	// Test empty repo
	commitTime, err := GetLastCommitTime(repoPath)
	if err != nil {
		t.Errorf("expected no error for empty repository, got %v", err)
	}
	if !commitTime.IsZero() {
		t.Errorf("expected zero time for empty repository, got %v", commitTime)
	}

	now := time.Now().Unix()
	commitFile(t, repoPath, "test.txt", "hello")

	commitTime, err = GetLastCommitTime(repoPath)
	if err != nil {
		t.Fatalf("GetLastCommitTime failed: %v", err)
	}

	if commitTime.Unix() < now {
		t.Errorf("expected commit time to be at least %d, got %d", now, commitTime.Unix())
	}
}

func TestPullEmptyRepo(t *testing.T) {
	tmpDir := t.TempDir()
	remote := filepath.Join(tmpDir, "remote.git")
	repoPath := filepath.Join(tmpDir, "repo")

	runGit(t, tmpDir, "init", "--bare", "-b", "main", remote)
	if err := Clone(remote, repoPath, false); err != nil {
		t.Fatalf("failed to clone empty repository: %v", err)
	}

	// Pulling from a remote that is still empty should not error
	if err := Pull(repoPath); err != nil {
		t.Errorf("expected no error for pull on empty repository, got %v", err)
	}

	// Other failures should be reported even though the local repository is empty
	if err := os.RemoveAll(remote); err != nil {
		t.Fatalf("failed to remove remote: %v", err)
	}
	if err := Pull(repoPath); err == nil {
		t.Error("expected an error for pull from a missing remote, got nil")
	}
}

// fakeGit puts a shell script named "git" at the front of PATH.
func fakeGit(t *testing.T, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("requires a POSIX shell")
	}
	binDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binDir, "git"), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatalf("failed to write fake git: %v", err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestSyncRemovesPartialClone(t *testing.T) {
	// Called as: git clone <url> <path>
	fakeGit(t, "mkdir -p \"$3/.git\"\nexec sleep 30\n")
	shorten(t, &cloneTimeout, time.Second)

	dest := filepath.Join(t.TempDir(), "dest")
	if err := Sync("https://example.com/user/repo", dest, true); err == nil {
		t.Fatal("expected an error from a timed-out clone, got nil")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Errorf("expected partial clone to be removed, stat returned: %v", err)
	}
}

func TestSyncKeepsRepoAfterFailedCheckout(t *testing.T) {
	// Git keeps the repository if the clone succeeded but the checkout failed.
	fakeGit(t, "mkdir -p \"$3/.git\"\nexit 128\n")

	dest := filepath.Join(t.TempDir(), "dest")
	if err := Sync("https://example.com/user/repo", dest, true); err == nil {
		t.Fatal("expected an error from a failed clone, got nil")
	}
	if _, err := os.Stat(filepath.Join(dest, ".git")); err != nil {
		t.Errorf("expected repository to be kept: %v", err)
	}
}

func TestSyncKeepsDanglingSymlink(t *testing.T) {
	tmpDir := t.TempDir()
	srcRepo := newSourceRepo(t)

	dest := filepath.Join(tmpDir, "dest")
	if err := os.Symlink(filepath.Join(tmpDir, "missing", "repo"), dest); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	if err := Sync(srcRepo, dest, false); err == nil {
		t.Error("expected an error for a dangling symlink, got nil")
	}
	if _, err := os.Lstat(dest); err != nil {
		t.Errorf("expected symlink to be kept: %v", err)
	}
}

func TestRunGitCmdLingeringChild(t *testing.T) {
	// The background process holds the output pipe open after git exits.
	fakeGit(t, "sleep 2 &\necho ok\n")
	shorten(t, &outputWaitDelay, 100*time.Millisecond)

	output, err := runGitCmd(time.Minute, false, "fetch")
	if err != nil {
		t.Errorf("expected success, got %v", err)
	}
	if string(output) != "ok\n" {
		t.Errorf("unexpected output: %q", output)
	}
}

func TestRunGitCmdTimeout(t *testing.T) {
	fakeGit(t, "exec sleep 30\n")

	start := time.Now()
	_, err := runGitCmd(100*time.Millisecond, false, "fetch")
	if !errors.Is(err, errTimedOut) {
		t.Errorf("expected a timeout error, got %v", err)
	}
	if elapsed := time.Since(start); elapsed > 15*time.Second {
		t.Errorf("command was not stopped promptly: took %s", elapsed)
	}
}
