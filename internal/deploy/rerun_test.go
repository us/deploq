package deploy

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/us/deploq/internal/config"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// testRepo is a project folder with an origin that commits can be pushed to.
type testRepo struct {
	t          *testing.T
	work, path string
}

func newTestRepo(t *testing.T) *testRepo {
	t.Helper()
	root := t.TempDir()
	r := &testRepo{t: t, work: filepath.Join(root, "work"), path: filepath.Join(root, "project")}
	git(t, root, "init", "-q", "--bare", "-b", "main", "origin.git")
	git(t, root, "init", "-q", "-b", "main", "work")
	git(t, r.work, "remote", "add", "origin", filepath.Join(root, "origin.git"))
	r.push()
	git(t, root, "clone", "-q", filepath.Join(root, "origin.git"), "project")
	return r
}

func (r *testRepo) push() string {
	r.t.Helper()
	git(r.t, r.work, "commit", "-q", "--allow-empty", "-m", "change")
	git(r.t, r.work, "push", "-q", "origin", "main")
	return git(r.t, r.work, "rev-parse", "HEAD")
}

// heldDeploys returns a project whose deploy command writes its SHA to the
// returned log and then waits until the returned release function is called, or
// at most about 20 seconds, so that a failed test leaves no shell behind.
func heldDeploys(t *testing.T, r *testRepo, after string) (p *config.ProjectConfig, runs func() []string, release func()) {
	t.Helper()
	dir := t.TempDir()
	log, gate := filepath.Join(dir, "runs"), filepath.Join(dir, "gate")
	p = &config.ProjectConfig{
		Path: r.path, Branch: "main", DeployTimeout: 30 * time.Second,
		DeployCommand: fmt.Sprintf("echo $DEPLOQ_SHA >> %s; i=0; while [ ! -e %s ] && [ $i -lt 1000 ]; do i=$((i+1)); sleep 0.02; done; %s", log, gate, after),
	}
	runs = func() []string {
		b, _ := os.ReadFile(log)
		return strings.Fields(string(b))
	}
	release = func() {
		if err := os.WriteFile(gate, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(release)
	return p, runs, release
}

func waitForRuns(t *testing.T, runs func() []string, n int) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); len(runs()) < n; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%d runs started, want %d", len(runs()), n)
		}
	}
}

func waitIdle(t *testing.T, d *Deployer) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := d.Wait(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestDeploy_RequestsDuringARunAreBuiltOnce(t *testing.T) {
	both, releaseOnly := []string{"push", "release"}, []string{"release"}
	tests := []struct {
		name     string
		trigger  []string
		requests []string // "push": a new commit and its webhook, "release": a webhook without SHA
		runs     int
	}{
		{"push", both, []string{"push"}, 2},
		{"release, its commit was pushed", both, []string{"release"}, 1},
		{"release of a project without pushes", releaseOnly, []string{"release", "release"}, 2},
		{"push then release", both, []string{"push", "release"}, 2},
		{"three pushes and two releases", both, []string{"push", "release", "push", "release", "push"}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newTestRepo(t)
			p, runs, release := heldDeploys(t, r, "true")
			p.Trigger = tt.trigger
			d := New(&config.Config{})
			tip := git(t, r.work, "rev-parse", "HEAD")

			d.Deploy("p", p, tip)
			waitForRuns(t, runs, 1)
			for _, req := range tt.requests {
				sha := ""
				if req == "push" {
					tip = r.push()
					sha = tip
				}
				if _, coalesced, _ := d.Deploy("p", p, sha); !coalesced {
					t.Fatalf("%s during a run was not coalesced", req)
				}
			}
			release()
			waitIdle(t, d)

			got := runs()
			if len(got) != tt.runs {
				t.Fatalf("%d runs, want %d", len(got), tt.runs)
			}
			if last := got[len(got)-1]; last != tip {
				t.Errorf("last run deployed %s, want the newest commit %s", last, tip)
			}
			if s := d.Status("p"); s.Step != "done" || s.SHA != tip {
				t.Errorf("status = %s %s, want done %s", s.Step, s.SHA, tip)
			}
		})
	}
}

// A deploy script that runs out of time asks for one more run of its own commit
// after it has failed. That request must start a run.
func TestDeploy_FailedCommitCanBeSentAgain(t *testing.T) {
	r := newTestRepo(t)
	p, runs, release := heldDeploys(t, r, "false")
	release()
	d := New(&config.Config{})
	sha := git(t, r.work, "rev-parse", "HEAD")
	for range 2 {
		if duplicate, coalesced, _ := d.Deploy("p", p, sha); duplicate || coalesced {
			t.Fatalf("duplicate=%v coalesced=%v, want a new run", duplicate, coalesced)
		}
		waitIdle(t, d)
	}
	if n := len(runs()); n != 2 {
		t.Errorf("%d runs, want 2", n)
	}
}

// A command that sends its own commit and always fails must not repeat for ever.
func TestDeploy_SameCommitDuringAFailingRunIsNotTriedAgain(t *testing.T) {
	r := newTestRepo(t)
	p, runs, release := heldDeploys(t, r, "false")
	d := New(&config.Config{})
	sha := git(t, r.work, "rev-parse", "HEAD")
	d.Deploy("p", p, sha)
	waitForRuns(t, runs, 1)
	if _, coalesced, _ := d.Deploy("p", p, sha); !coalesced {
		t.Fatal("the same commit during its run was not coalesced")
	}
	release()
	waitIdle(t, d)
	if n := len(runs()); n != 1 {
		t.Errorf("%d runs, want 1", n)
	}
}

// A commit whose checks fail must not ship because a release event arrived
// while it waited for them.
func TestDeploy_ReleaseDuringAFailedGateShipsNothing(t *testing.T) {
	r := newTestRepo(t)
	before := git(t, r.path, "rev-parse", "HEAD")
	p, runs, release := heldDeploys(t, r, "true")
	release()
	p.Trigger = []string{"push", "release"}
	p.RequireStatusChecks, p.RequiredCheckNames = true, []string{"test"}
	p.ChecksDiscoveryTimeout, p.StatusCheckMaxWait = 5*time.Second, 10*time.Second
	git(t, r.path, "remote", "set-url", "origin", "https://github.com/owner/repo.git")

	asked, answer := make(chan struct{}), make(chan struct{})
	t.Setenv("DEPLOQ_GITHUB_TOKEN", "x")
	d := New(&config.Config{})
	realTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = realTransport })
	http.DefaultTransport = roundTrip(func(req *http.Request) (*http.Response, error) {
		close(asked)
		<-answer
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Request: req, Body: io.NopCloser(strings.NewReader(
			`{"check_runs":[{"name":"test","status":"completed","conclusion":"failure","id":1}]}`))}, nil
	})

	red := r.push()
	d.Deploy("p", p, red)
	<-asked
	if _, coalesced, _ := d.Deploy("p", p, ""); !coalesced {
		t.Fatal("release during a run was not coalesced")
	}
	close(answer)
	waitIdle(t, d)

	if n := len(runs()); n != 0 {
		t.Errorf("%d deploys of a commit with a failed check", n)
	}
	if head := git(t, r.path, "rev-parse", "HEAD"); head != before {
		t.Errorf("project moved to %s", head)
	}
	if s := d.Status("p"); s.Step != "status_check" {
		t.Errorf("status step = %q, want status_check", s.Step)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
