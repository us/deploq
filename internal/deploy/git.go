package deploy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"strings"
	"time"
)

const maxOutputSize = 1 << 20 // 1 MB

// limitedWriter keeps the last limit bytes written to it: the end of a build log
// is where the error is.
//
// Write must report every byte as written. A short count makes os/exec stop
// reading the pipe, and the command then dies of SIGPIPE in the middle of its work.
type limitedWriter struct {
	buf   []byte
	limit int
}

func (lw *limitedWriter) Write(p []byte) (int, error) {
	n := len(p)
	if len(p) > lw.limit {
		p = p[len(p)-lw.limit:]
	}
	lw.buf = append(lw.buf, p...)
	// Cut only at twice the limit, so that not every write moves the whole buffer.
	if len(lw.buf) > 2*lw.limit {
		lw.buf = append(lw.buf[:0], lw.buf[len(lw.buf)-lw.limit:]...)
	}
	return n, nil
}

func (lw *limitedWriter) String() string {
	return string(lw.buf[max(0, len(lw.buf)-lw.limit):])
}

func newLimitedWriter() *limitedWriter {
	return &limitedWriter{limit: maxOutputSize}
}

// runCommand executes a command with limited output capture.
func runCommand(ctx context.Context, dir string, args ...string) (stdout, stderr string, err error) {
	out := newLimitedWriter()
	errOut := newLimitedWriter()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Stdout = io.Writer(out)
	cmd.Stderr = io.Writer(errOut)
	configureProcessGroup(cmd)

	// A clean exit whose backgrounded child held the pipe past WaitDelay
	// (exec.ErrWaitDelay) is a success, not a command failure.
	if err := cmd.Run(); err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return out.String(), errOut.String(), err
	}
	return out.String(), errOut.String(), nil
}

// fetchRetryDelays are the waits before each retry of a fetch that failed on a
// transient remote error, so a fetch is tried at most len+1 times.
var fetchRetryDelays = []time.Duration{5 * time.Second, 15 * time.Second, 30 * time.Second}

// transientFetchErrors mark a fetch failure worth retrying. Git prints "Could not
// read from remote repository" after any failure of the transport, including
// GitHub briefly answering "Repository not found" or "Permission denied
// (publickey)" to a deploy key that works a moment later; the retry is bounded,
// so a key that is really refused still fails within seconds.
var transientFetchErrors = []string{
	"Could not read from remote repository",
	"Could not resolve host",
	"Connection reset",
	"Connection timed out",
	"Connection closed",
	"closed by remote host",
	"the remote end hung up unexpectedly",
	"early EOF",
	"unexpected disconnect",
	"RPC failed",
}

func isTransientFetchError(stderr string) bool {
	for _, s := range transientFetchErrors {
		if strings.Contains(stderr, s) {
			return true
		}
	}
	return false
}

// GitFetch runs git fetch origin <branch> in the given directory, retrying a
// transient remote failure with backoff.
func GitFetch(ctx context.Context, dir, branch string) (string, error) {
	for attempt := 0; ; attempt++ {
		_, stderr, err := runCommand(ctx, dir, "git", "fetch", "origin", branch)
		if err == nil {
			return "", nil
		}
		if attempt == len(fetchRetryDelays) || !isTransientFetchError(stderr) || ctx.Err() != nil {
			return stderr, fmt.Errorf("git fetch: %w", err)
		}
		delay := fetchRetryDelays[attempt]
		slog.Warn("git fetch failed, retrying", "dir", dir, "attempt", attempt+1, "retry_in", delay, "error", err, "output", strings.TrimSpace(stderr))
		select {
		case <-ctx.Done():
			return stderr, fmt.Errorf("git fetch: %w", err)
		case <-time.After(delay):
		}
	}
}

// GitReset runs git reset --hard origin/<branch> in the given directory.
func GitReset(ctx context.Context, dir, branch string) (string, error) {
	_, stderr, err := runCommand(ctx, dir, "git", "reset", "--hard", "origin/"+branch)
	if err != nil {
		return stderr, fmt.Errorf("git reset: %w", err)
	}
	return "", nil
}

// GitResetToSHA runs git reset --hard <sha> in the given directory. Used on the
// CI-gated path so the deploy lands on the EXACT commit whose checks were
// verified, not whatever origin/<branch> advanced to during the CI wait (the
// TOCTOU that would otherwise let an ungated commit ship). Callers must only use
// this with a non-empty, validated SHA; empty-SHA paths (release, CLI) keep
// GitReset(branch).
func GitResetToSHA(ctx context.Context, dir, sha string) (string, error) {
	_, stderr, err := runCommand(ctx, dir, "git", "reset", "--hard", sha)
	if err != nil {
		return stderr, fmt.Errorf("git reset to %s: %w", sha, err)
	}
	return "", nil
}

// GitCurrentSHA returns the current HEAD SHA in the given directory.
func GitCurrentSHA(ctx context.Context, dir string) (string, error) {
	stdout, _, err := runCommand(ctx, dir, "git", "rev-parse", "HEAD")
	if err != nil {
		return "", fmt.Errorf("git rev-parse HEAD: %w", err)
	}
	return strings.TrimSpace(stdout), nil
}
