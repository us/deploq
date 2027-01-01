package github

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

var (
	sshRemoteRe    = regexp.MustCompile(`^git@([^:]+):([^/]+)/([^/]+?)(?:\.git)?$`)
	httpsRemoteRe  = regexp.MustCompile(`^https?://([^/]+)/([^/]+)/([^/]+?)(?:\.git)?$`)
	validOwnerRepo = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)
)

// ParseRemoteURL extracts owner and repo from a git remote URL.
// Supports SSH (git@github.com:owner/repo.git) and HTTPS (https://github.com/owner/repo.git) formats.
// Its errors never repeat the URL or a part of it, because it can hold a token and
// the error goes into the log, the status and the failure hook.
func ParseRemoteURL(url string) (owner, repo string, err error) {
	url = strings.TrimSpace(url)

	if m := sshRemoteRe.FindStringSubmatch(url); m != nil {
		return validateOwnerRepo(m[2], m[3])
	}
	if m := httpsRemoteRe.FindStringSubmatch(url); m != nil {
		return validateOwnerRepo(m[2], m[3])
	}

	return "", "", errors.New("unable to parse the URL of the git remote origin: want git@host:owner/repo or https://host/owner/repo")
}

func validateOwnerRepo(owner, repo string) (string, string, error) {
	if !validOwnerRepo.MatchString(owner) {
		return "", "", errors.New("invalid owner format in the URL of the git remote origin")
	}
	if !validOwnerRepo.MatchString(repo) {
		return "", "", errors.New("invalid repo format in the URL of the git remote origin")
	}
	return owner, repo, nil
}

// GetRemoteURL runs git to get the origin remote URL for a repo directory.
func GetRemoteURL(ctx context.Context, dir string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "remote", "get-url", "origin")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git remote get-url origin: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}
