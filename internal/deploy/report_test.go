package deploy

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/us/deploq/internal/config"
)

// report returns what /status answers for project p, as its reader sees it.
func report(t *testing.T, d *Deployer) (answer struct {
	Status, SHA, Step string
	Running           *struct {
		SHA, Step string
		Since     time.Time
	}
	Waiting *struct{ SHA string }
}) {
	t.Helper()
	b, err := json.Marshal(d.Report("p"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &answer); err != nil {
		t.Fatal(err)
	}
	return answer
}

func TestReport_ShowsTheRunningAndTheWaitingDeploy(t *testing.T) {
	r := newTestRepo(t)
	p, runs, release := heldDeploys(t, r, "true")
	d := New(&config.Config{Projects: map[string]*config.ProjectConfig{"p": p}})

	if got := report(t, d); got.Status != "no deploys yet" || got.Running != nil || got.Waiting != nil {
		t.Errorf("before the first deploy: %+v", got)
	}

	start := time.Now()
	first := r.push()
	d.Deploy("p", p, first)
	if got := report(t, d); got.Running == nil {
		t.Error("an accepted deploy is not shown as running at once")
	}
	waitForRuns(t, runs, 1)
	got := report(t, d)
	if got.Status != "no deploys yet" || got.Running == nil || got.Waiting != nil {
		t.Fatalf("during the first deploy: %+v", got)
	}
	if got.Running.SHA != first || got.Running.Step != "deploy_command" || got.Running.Since.Before(start) || got.Running.Since.After(time.Now()) {
		t.Errorf("running = %+v, want %s at deploy_command since now", *got.Running, first)
	}

	d.Deploy("p", p, first) // the same commit again brings no second deploy
	if got := report(t, d); got.Waiting != nil {
		t.Errorf("waiting = %+v after the same commit was sent again", *got.Waiting)
	}

	second := r.push()
	d.Deploy("p", p, second)
	if got := report(t, d); got.Waiting == nil || got.Waiting.SHA != second || got.Running == nil || got.Running.SHA != first {
		t.Errorf("with a second commit sent: %+v, want %s running and %s waiting", got, first, second)
	}

	release()
	waitIdle(t, d)
	if got := report(t, d); got.Status != "" || got.SHA != second || got.Step != "done" || got.Running != nil || got.Waiting != nil {
		t.Errorf("after the last deploy: %+v, want only the result of %s", got, second)
	}
}

func TestReport_BranchTipWaitsWithoutACommit(t *testing.T) {
	r := newTestRepo(t)
	p, runs, release := heldDeploys(t, r, "true")
	p.Trigger = []string{"release"}
	d := New(&config.Config{Projects: map[string]*config.ProjectConfig{"p": p}})

	tip := r.push()
	d.Deploy("p", p, "")
	waitForRuns(t, runs, 1)
	d.Deploy("p", p, "")
	if got := report(t, d); got.Running == nil || got.Running.SHA != tip || got.Waiting == nil || got.Waiting.SHA != "" {
		t.Errorf("%+v, want %s running and a waiting deploy without a commit", got, tip)
	}
	release()
	waitIdle(t, d)
}

func TestReport_FailureHookIsPartOfTheRun(t *testing.T) {
	r := newTestRepo(t)
	gate := filepath.Join(t.TempDir(), "gate")
	p := &config.ProjectConfig{
		Path: r.path, Branch: "main", DeployTimeout: time.Minute, DeployCommand: "exit 1",
		OnFailure: fmt.Sprintf("i=0; while [ ! -e %s ] && [ $i -lt 500 ]; do i=$((i+1)); sleep 0.02; done", gate),
	}
	d := New(&config.Config{Projects: map[string]*config.ProjectConfig{"p": p}})
	sha := r.push()
	d.Deploy("p", p, sha)
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		got := report(t, d)
		if got.Running != nil && got.Running.Step == "on_failure" {
			if got.Step != "deploy_command" || got.Running.SHA != sha {
				t.Errorf("during the hook: %+v", got)
			}
			break
		}
		if time.Now().After(end) {
			t.Fatalf("the hook was never shown: %+v", got)
		}
	}
	git(t, r.path, "init", "-q", "--bare", gate) // any file ends the hook
	waitIdle(t, d)
	if got := report(t, d); got.Running != nil {
		t.Errorf("running = %+v after the hook ended", *got.Running)
	}
}
