// Package git provides wrappers for git operations.
package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	pullTimeout  = 30 * time.Minute // long enough for large repositories on slow links
	fetchTimeout = 2 * time.Minute
	localTimeout = 1 * time.Minute // commands that do not contact the remote
)

// These are variables so that tests can shorten them.
var (
	cloneTimeout = 30 * time.Minute

	// outputWaitDelay bounds how long to wait for output after a git command exits or is
	// killed, as its child processes (e.g., ssh) can outlive it and hold the output pipe open.
	outputWaitDelay = 5 * time.Second
)

// errTimedOut indicates that a git command was killed for running too long.
var errTimedOut = errors.New("timed out")

// runGitCmd executes a git command with the given arguments and returns its stdout.
// If the command fails, the error includes anything git wrote to stderr.
// It enforces non-interactive behavior and strict host key checking.
// The command is killed, and an error returned, if it runs longer than timeout.
// The acceptNewHosts flag controls whether new host keys are accepted automatically.
//
// Security: Uses exec.CommandContext which passes arguments directly to git without
// shell interpretation, preventing shell injection attacks. GIT_SSH_COMMAND inherits
// Git's trust model—the environment must be trusted, as with any Git operation.
func runGitCmd(timeout time.Duration, acceptNewHosts bool, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", args...) //#nosec G204
	cmd.WaitDelay = outputWaitDelay

	strictHostKeyChecking := "yes"
	if acceptNewHosts {
		strictHostKeyChecking = "accept-new"
	}

	sshOptions := fmt.Sprintf("-o StrictHostKeyChecking=%s -o BatchMode=yes -o ConnectTimeout=10", strictHostKeyChecking)

	var sshCommand string
	if existingSSH := os.Getenv("GIT_SSH_COMMAND"); existingSSH != "" {
		// Append our options to user's command; our options win for duplicates (last-wins)
		// This preserves user's SSH config while ensuring our security settings take precedence
		sshCommand = existingSSH + " " + sshOptions
	} else {
		sshCommand = "ssh " + sshOptions
	}

	cmd.Env = append(os.Environ(),
		"LC_ALL=C", // we match on git's messages, so they must not be translated
		"GIT_TERMINAL_PROMPT=0",
		fmt.Sprintf("GIT_SSH_COMMAND=%s", sshCommand))

	var outBuf, errBuf strings.Builder
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if errors.Is(err, exec.ErrWaitDelay) {
		// Git itself succeeded, but a child process still holds the output pipe open.
		err = nil
	}
	if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		err = fmt.Errorf("%w after %s", errTimedOut, timeout)
	}
	if stderr := strings.TrimSpace(errBuf.String()); err != nil && stderr != "" {
		err = fmt.Errorf("%w\n%s", err, stderr)
	}
	return outBuf.String(), err
}

// runLocal runs a git command that does not contact the remote in the repository at path.
func runLocal(path string, args ...string) (string, error) {
	return runGitCmd(localTimeout, false, append([]string{"-C", path}, args...)...)
}

// Sync ensures the repository at the given URL is present and up-to-date at the given path.
// See Clone for the meaning of useHTTP.
func Sync(url, path string, useHTTP bool) error {
	exists, err := checkRepo(path)
	if err != nil {
		return err
	}
	if exists {
		return Pull(path)
	}

	err = Clone(url, path, useHTTP)
	if errors.Is(err, errTimedOut) {
		// A killed clone can leave a partial repository behind, which the next sync
		// would try to pull. After any other failure, git cleans up after itself, and
		// whatever is at path may be worth keeping (e.g., if only the checkout failed).
		if rmErr := os.RemoveAll(path); rmErr != nil {
			return fmt.Errorf("%w (and failed to remove partial clone: %w)", err, rmErr)
		}
	}
	return err
}

// checkRepo reports whether there is a repository at path. It returns an error if something
// else is there; git itself would search the parent directories for a repository.
func checkRepo(path string) (exists bool, err error) {
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return false, fmt.Errorf("path %s exists but is not a directory", path)
	}
	if _, err := os.Stat(filepath.Join(path, ".git")); err != nil {
		return false, fmt.Errorf("path %s exists but is not a git repository", path)
	}
	return true, nil
}

// Clone clones a repository.
// It converts an HTTP(S) URL to SSH unless useHTTP is true, in which case url is used as is.
func Clone(url, path string, useHTTP bool) error {
	if !useHTTP {
		url = ToSSH(url)
	}

	if err := validateURL(url); err != nil {
		return err
	}

	// Accept a new host key (only here on clone) to streamline if using this tool
	// is the first time the user has connected to the Git/SSH host.
	_, err := runGitCmd(cloneTimeout, true, "clone", url, path)
	if err != nil {
		return fmt.Errorf("git clone failed: %w", err)
	}
	return nil
}

// ToSSH converts an HTTP/HTTPS git URL to an SSH git URL.
// If the URL is already an SSH URL or not an HTTP URL, it is returned unchanged.
func ToSSH(url string) string {
	u := strings.TrimPrefix(url, "https://")
	u = strings.TrimPrefix(u, "http://")
	if u == url {
		// url was not an HTTP URL.
		return url
	}
	u = strings.TrimSuffix(u, "/")
	parts := strings.SplitN(u, "/", 2)
	if len(parts) == 2 {
		repoPath := parts[1]
		if !strings.HasSuffix(repoPath, ".git") {
			repoPath += ".git"
		}
		return fmt.Sprintf("git@%s:%s", parts[0], repoPath)
	}
	return url
}

// Pull pulls changes in an existing repository.
func Pull(path string) error {
	_, err := runGitCmd(pullTimeout, false, "-C", path, "pull")
	if err != nil {
		// Pulling fails if the remote is still empty, but there is nothing to sync.
		// Any other failure must be reported, even if the local repository is empty.
		if strings.Contains(err.Error(), "no such ref was fetched") {
			if count, _, countErr := commitSummary(path); countErr == nil && count == 0 {
				return nil
			}
		}
		return fmt.Errorf("git pull failed: %w", err)
	}
	return nil
}

func validateURL(url string) error {
	// Defensive validation. Shell injection is not possible due to exec.CommandContext,
	// but this prevents obvious misuse (spaces, option injection via leading "-").
	// Known limitations: does not block file:// protocol or other git protocols.
	if strings.Contains(url, " ") || strings.HasPrefix(url, "-") {
		return fmt.Errorf("invalid git URL: %s", url)
	}
	return nil
}

// Fetch fetches from the remote.
func Fetch(path string) error {
	_, err := runGitCmd(fetchTimeout, false, "-C", path, "fetch")
	if err != nil {
		return fmt.Errorf("git fetch failed: %w", err)
	}
	return nil
}
