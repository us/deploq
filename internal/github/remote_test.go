package github

import (
	"strings"
	"testing"
)

func TestParseRemoteURL_SSH(t *testing.T) {
	owner, repo, err := ParseRemoteURL("git@github.com:myorg/myrepo.git")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if owner != "myorg" {
		t.Errorf("owner = %q, want %q", owner, "myorg")
	}
	if repo != "myrepo" {
		t.Errorf("repo = %q, want %q", repo, "myrepo")
	}
}

func TestParseRemoteURL_SSH_NoGitSuffix(t *testing.T) {
	owner, repo, err := ParseRemoteURL("git@github.com:myorg/myrepo")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if owner != "myorg" || repo != "myrepo" {
		t.Errorf("got %q/%q, want myorg/myrepo", owner, repo)
	}
}

func TestParseRemoteURL_HTTPS(t *testing.T) {
	owner, repo, err := ParseRemoteURL("https://github.com/myorg/myrepo.git")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if owner != "myorg" {
		t.Errorf("owner = %q, want %q", owner, "myorg")
	}
	if repo != "myrepo" {
		t.Errorf("repo = %q, want %q", repo, "myrepo")
	}
}

func TestParseRemoteURL_HTTPS_NoGitSuffix(t *testing.T) {
	owner, repo, err := ParseRemoteURL("https://github.com/myorg/myrepo")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if owner != "myorg" || repo != "myrepo" {
		t.Errorf("got %q/%q, want myorg/myrepo", owner, repo)
	}
}

func TestParseRemoteURL_Invalid(t *testing.T) {
	tests := []string{
		"not-a-url",
		"ftp://example.com/repo",
		"",
	}
	for _, url := range tests {
		_, _, err := ParseRemoteURL(url)
		if err == nil {
			t.Errorf("expected error for URL %q", url)
		}
	}
}

func TestParseRemoteURL_ValidOwnerRepo(t *testing.T) {
	// Hyphen, dot, underscore should be accepted
	owner, repo, err := ParseRemoteURL("https://github.com/my-org.test/my_repo.git")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if owner != "my-org.test" || repo != "my_repo" {
		t.Errorf("got %q/%q, want my-org.test/my_repo", owner, repo)
	}
}

func TestParseRemoteURL_DotsInTheRepoName(t *testing.T) {
	for url, want := range map[string]string{
		"git@github.com:us/example.com.git":              "example.com",
		"git@github.com:us/example.com":                  "example.com",
		"https://github.com/us/next.js.git":              "next.js",
		"https://github.com/us/next.js":                  "next.js",
		"https://x-access-token:tok@github.com/us/a.b.c": "a.b.c",
		"https://github.com/us/.github.git":              ".github",
	} {
		owner, repo, err := ParseRemoteURL(url)
		if err != nil || owner != "us" || repo != want {
			t.Errorf("%s: got %q/%q, %v, want us/%s", url, owner, repo, err, want)
		}
	}
}

func TestParseRemoteURL_ErrorsHideCredentials(t *testing.T) {
	for _, url := range []string{
		"https://user:hunter22@github.com/only-owner",
		"https://hunter22@github.com/a/b/c.git",
		"https://github.com/user:hunter22@host/repo.git",
		"https://github.com/owner/re:hunter22@po.git",
		"ssh://user:hunter22@github.com/owner/repo.git",
	} {
		_, _, err := ParseRemoteURL(url)
		if err == nil {
			t.Errorf("%s: want an error", url)
		} else if strings.Contains(err.Error(), "hunter22") {
			t.Errorf("the error shows the password: %v", err)
		}
	}
}
