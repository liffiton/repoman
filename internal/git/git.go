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

// runGitCmd executes a git command with the given arguments and returns its output.
// It enforces non-interactive behavior and strict host key checking.
// The command is killed, and an error returned, if it runs longer than timeout.
// The acceptNewHosts flag controls whether new host keys are accepted automatically.
//
// Security: Uses exec.CommandContext which passes arguments directly to git without
// shell interpretation, preventing shell injection attacks. GIT_SSH_COMMAND inherits
// Git's trust model—the environment must be trusted, as with any Git operation.
func runGitCmd(timeout time.Duration, acceptNewHosts bool, args ...string) (stdout, stderr string, err error) {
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
	err = cmd.Run()
	if errors.Is(err, exec.ErrWaitDelay) {
		// Git itself succeeded, but a child process still holds the output pipe open.
		err = nil
	}
	if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		err = fmt.Errorf("%w after %s", errTimedOut, timeout)
	}
	return outBuf.String(), errBuf.String(), err
}

// runLocal runs a git command that does not contact the remote in the repository at path.
// It returns only stdout, so that warnings cannot be mistaken for results.
func runLocal(path string, args ...string) (string, error) {
	stdout, _, err := runGitCmd(localTimeout, false, append([]string{"-C", path}, args...)...)
	return stdout, err
}

// Sync ensures the repository at the given URL is present and up-to-date at the given path.
// It uses the SSH URL by default unless useHTTP is true.
func Sync(url, path string, useHTTP bool) error {
	if info, err := os.Stat(path); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("path %s exists but is not a directory", path)
		}
		if _, err := os.Stat(filepath.Join(path, ".git")); err != nil {
			return fmt.Errorf("path %s exists but is not a git repository", path)
		}
		return Pull(path)
	} else if !os.IsNotExist(err) {
		return err
	}

	err := Clone(url, path, useHTTP)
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

// Clone clones a repository.
// It uses the SSH URL by default unless useHTTP is true.
func Clone(url, path string, useHTTP bool) error {
	if useHTTP {
		url = ToHTTP(url)
	} else {
		url = ToSSH(url)
	}

	if err := validateURL(url); err != nil {
		return err
	}

	// Accept a new host key (only here on clone) to streamline if using this tool
	// is the first time the user has connected to the Git/SSH host.
	_, stderr, err := runGitCmd(cloneTimeout, true, "clone", url, path)
	if err != nil {
		return wrapGitError(err, stderr, "git clone")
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

// ToHTTP converts an SSH git URL to an HTTPS git URL.
// If the URL is already an HTTPS URL or not an SSH URL, it is returned unchanged.
func ToHTTP(url string) string {
	if strings.HasPrefix(url, "git@") {
		u := strings.TrimPrefix(url, "git@")
		u = strings.TrimSuffix(u, ".git")
		parts := strings.SplitN(u, ":", 2)
		if len(parts) == 2 {
			return fmt.Sprintf("https://%s/%s", parts[0], parts[1])
		}
	} else if strings.HasPrefix(url, "ssh://git@") {
		u := strings.TrimPrefix(url, "ssh://git@")
		u = strings.TrimSuffix(u, ".git")
		return "https://" + u
	}
	return url
}

// Pull pulls changes in an existing repository.
func Pull(path string) error {
	_, stderr, err := runGitCmd(pullTimeout, false, "-C", path, "pull")
	if err != nil {
		// Pulling fails if the remote is still empty, but there is nothing to sync.
		// Any other failure must be reported, even if the local repository is empty.
		if strings.Contains(stderr, "no such ref was fetched") {
			if count, _, countErr := commitSummary(path); countErr == nil && count == 0 {
				return nil
			}
		}
		return wrapGitError(err, stderr, "git pull")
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
	_, stderr, err := runGitCmd(fetchTimeout, false, "-C", path, "fetch")
	if err != nil {
		return wrapGitError(err, stderr, "git fetch")
	}
	return nil
}

func wrapGitError(err error, stderr, operation string) error {
	errMsg := err.Error()

	hint := ""

	switch {
	case strings.Contains(stderr, "Permission denied, please try again"),
		strings.Contains(stderr, "Permission denied (publickey)"),
		strings.Contains(stderr, "publickey"),
		strings.Contains(errMsg, "exit status 255"):
		hint = "SSH authentication failed. Ensure your SSH key is added to ssh-agent (ssh-add) and your public key is registered with the remote server."

	case strings.Contains(stderr, "Authentication failed"),
		strings.Contains(stderr, "401"),
		strings.Contains(stderr, "403"),
		strings.Contains(stderr, "Logon failed"):
		hint = "HTTP authentication failed. Configure a Git credential helper or check your credentials."

	case strings.Contains(stderr, "Connection refused"),
		strings.Contains(stderr, "Connection timed out"):
		hint = "Connection refused/timed out. The remote server may be down or unreachable."

	case strings.Contains(stderr, "Host key verification failed"):
		hint = "SSH host key verification failed. This is a security issue - investigate before proceeding."

	case strings.Contains(stderr, "fatal: bad object") || strings.Contains(stderr, "fatal: remote error"):
		hint = "Remote error - the repository may not exist or you may not have access."
	}

	if hint != "" {
		return fmt.Errorf("%s failed: %w\n  hint: %s", operation, err, hint)
	}
	return fmt.Errorf("%s failed: %w", operation, err)
}
