package deploy

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/us/deploq/internal/config"
)

// captureLog returns what is logged until the test ends.
func captureLog(t *testing.T) func() string {
	t.Helper()
	var mu sync.Mutex
	var buf bytes.Buffer
	old := slog.Default()
	t.Cleanup(func() { slog.SetDefault(old) })
	slog.SetDefault(slog.New(slog.NewTextHandler(writerFunc(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return buf.Write(p)
	}), nil)))
	return func() string {
		mu.Lock()
		defer mu.Unlock()
		return buf.String()
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// notDeployed returns the log lines about requests that were dropped by a stop.
func notDeployed(log string) (lines []string) {
	for line := range strings.Lines(log) {
		if strings.Contains(line, "not deployed") {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestStop_FinishesTheRunningDeployAndStartsNoOther(t *testing.T) {
	r := newTestRepo(t)
	p, runs, release := heldDeploys(t, r, "true")
	d := New(&config.Config{Projects: map[string]*config.ProjectConfig{"p": p}})
	log := captureLog(t)

	first := r.push()
	d.Deploy("p", p, first)
	waitForRuns(t, runs, 1)
	second := r.push()
	d.Deploy("p", p, second)

	d.Stop()
	if lines := notDeployed(log()); len(lines) != 1 || !strings.Contains(lines[0], "project=p") || !strings.Contains(lines[0], second) {
		t.Errorf("the log has %q, want one line with the project and %s", lines, second)
	}
	if running, waiting := d.locker.Activity("p"); running == nil || waiting != nil {
		t.Errorf("running = %v, waiting = %v, want only the running deploy", running, waiting)
	}

	third := r.push()
	if _, _, err := d.Deploy("p", p, third); !errors.Is(err, ErrStopping) {
		t.Errorf("a request during the stop: err = %v, want ErrStopping", err)
	}
	if lines := notDeployed(log()); len(lines) != 2 || !strings.Contains(lines[1], third) {
		t.Errorf("the log has %q, want a second line with %s", lines, third)
	}

	release()
	waitIdle(t, d)
	if got := runs(); len(got) != 1 || got[0] != first {
		t.Errorf("runs = %v, want only %s", got, first)
	}
	if s := d.Status("p"); s.Step != "done" || s.SHA != first {
		t.Errorf("status = %s %s, want done %s", s.Step, s.SHA, first)
	}
	if _, _, err := d.Deploy("p", p, third); !errors.Is(err, ErrStopping) {
		t.Errorf("a request after the last deploy: err = %v, want ErrStopping", err)
	}
}

// The running commit sent again is no second deploy, so nothing is dropped.
func TestStop_SaysNothingAboutTheRunningCommit(t *testing.T) {
	r := newTestRepo(t)
	p, runs, release := heldDeploys(t, r, "true")
	d := New(&config.Config{Projects: map[string]*config.ProjectConfig{"p": p}})
	log := captureLog(t)
	sha := r.push()
	d.Deploy("p", p, sha)
	waitForRuns(t, runs, 1)
	d.Deploy("p", p, sha)
	d.Stop()
	release()
	waitIdle(t, d)
	if lines := notDeployed(log()); len(lines) != 0 {
		t.Errorf("the log has %q, want nothing", lines)
	}
}

func TestStop_EndsTheWaitForChecks(t *testing.T) {
	r := newTestRepo(t)
	before := git(t, r.path, "rev-parse", "HEAD")
	p, runs, release := heldDeploys(t, r, "true")
	release()
	p.RequireStatusChecks, p.RequiredCheckNames = true, []string{"test"}
	p.ChecksDiscoveryTimeout, p.StatusCheckMaxWait = 20*time.Second, 20*time.Second
	git(t, r.path, "remote", "set-url", "origin", "https://github.com/owner/repo.git")

	asked := make(chan struct{})
	t.Setenv("DEPLOQ_GITHUB_TOKEN", "x")
	d := New(&config.Config{Projects: map[string]*config.ProjectConfig{"p": p}})
	realTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = realTransport })
	http.DefaultTransport = roundTrip(func(req *http.Request) (*http.Response, error) {
		close(asked)
		<-req.Context().Done()
		return nil, req.Context().Err()
	})
	log := captureLog(t)

	sha := r.push()
	d.Deploy("p", p, sha)
	<-asked
	start := time.Now()
	d.Stop()
	waitIdle(t, d)
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("the stop took %s, want it at once", took)
	}
	if n := len(runs()); n != 0 {
		t.Errorf("%d deploys started", n)
	}
	if head := git(t, r.path, "rev-parse", "HEAD"); head != before {
		t.Errorf("project moved to %s", head)
	}
	if s := d.Status("p"); s.Step != "status_check" || s.SHA != sha || !errors.Is(s.Err, ErrStopping) {
		t.Errorf("status = %+v, want status_check with ErrStopping for %s", s, sha)
	}
	if !strings.Contains(log(), `msg="deploy failed" project=p sha=`+sha) {
		t.Errorf("the failure line does not name the commit:\n%s", log())
	}
}

func TestCancel_EndsTheRunningDeploy(t *testing.T) {
	r := newTestRepo(t)
	p, runs, _ := heldDeploys(t, r, "true")
	d := New(&config.Config{Projects: map[string]*config.ProjectConfig{"p": p}})
	d.Deploy("p", p, r.push())
	waitForRuns(t, runs, 1)
	d.Stop()
	d.Cancel()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := d.Wait(ctx); err != nil {
		t.Fatal("the deploy still runs")
	}
	if s := d.Status("p"); s.Step != "deploy_command" || s.Err == nil {
		t.Errorf("status = %+v, want a failed deploy_command", s)
	}
}
