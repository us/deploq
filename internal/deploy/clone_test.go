package deploy

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/us/deploq/internal/config"
)

func TestDeploy_ProjectsInOneCloneTakeTurnsWithGit(t *testing.T) {
	r := newTestRepo(t)
	if err := os.MkdirAll(filepath.Join(r.path, "web"), 0o755); err != nil {
		t.Fatal(err)
	}
	worktree := filepath.Join(t.TempDir(), "worktree")
	git(t, r.path, "worktree", "add", "-q", "-b", "other", worktree)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(filepath.Join(r.path, "web"), link); err != nil {
		t.Fatal(err)
	}
	// A git that fails, as the real one often does, when another one runs in the clone.
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin, busy := t.TempDir(), filepath.Join(t.TempDir(), "busy")
	script := fmt.Sprintf(`#!/bin/sh
case "$1" in fetch|reset) ;; *) exec %s "$@" ;; esac
mkdir %s || { echo "cannot lock ref" >&2; exit 128; }
sleep 0.1
rmdir %s
`, realGit, busy, busy)
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	d := New(&config.Config{})
	var wg sync.WaitGroup
	for name, path := range map[string]string{"api": r.path, "web": filepath.Join(r.path, "web"), "worker": r.path, "tree": worktree, "link": link} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := &config.ProjectConfig{Path: path, Branch: "main", DeployCommand: "true"}
			if res := d.DeploySync(context.Background(), name, p); res.Err != nil {
				t.Errorf("%s failed at %s: %v", name, res.Step, res.Err)
			}
		}()
	}
	wg.Wait()
}

func TestDeploy_WaitForTheCloneEndsWithTheDeploy(t *testing.T) {
	r := newTestRepo(t)
	d := New(&config.Config{})
	unlock, err := d.lockClone(context.Background(), r.path)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	p := &config.ProjectConfig{Path: r.path, Branch: "main", DeployCommand: "true"}
	if res := d.DeploySync(ctx, "p", p); res.Step != "git_fetch" || res.Err == nil {
		t.Errorf("result = %s, %v, want a failed git_fetch", res.Step, res.Err)
	}
}

func TestDeploy_AProjectDoesNotWaitForTheBuildOfAnotherInItsClone(t *testing.T) {
	r := newTestRepo(t)
	slow, runs, release := heldDeploys(t, r, "true")
	d := New(&config.Config{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		d.runGuarded("slow", slow, "")
	}()
	waitForRuns(t, runs, 1)

	// Much less than the build of slow, which goes on until release.
	p := &config.ProjectConfig{Path: r.path, Branch: "main", DeployCommand: "true", DeployTimeout: 5 * time.Second}
	if res := d.runGuarded("p", p, ""); res.Err != nil {
		t.Errorf("deploy failed at %s: %v", res.Step, res.Err)
	}
	release()
	<-done
}

func TestFailureHook_NamesTheRequestedCommitWhenTheFetchFails(t *testing.T) {
	fakeGit(t, 100, "fatal: couldn't find remote ref main")
	seen := filepath.Join(t.TempDir(), "seen")
	p := &config.ProjectConfig{
		Path: t.TempDir(), Branch: "main", DeployTimeout: time.Minute,
		OnFailure: fmt.Sprintf(`printf %%s "$DEPLOQ_STEP $DEPLOQ_SHA" > %s`, seen),
	}
	New(&config.Config{}).runGuarded("p", p, "abc1234")
	if got := read(t, seen); got != "git_fetch abc1234" {
		t.Errorf("the hook got %q, want the step and the requested commit", got)
	}
}

func TestRunCommand_HasNoTerminalToAskIn(t *testing.T) {
	// A session of its own has no terminal, whether or not this test has one.
	pidFile := filepath.Join(t.TempDir(), "pid")
	done := make(chan error, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_, _, err := runCommand(ctx, t.TempDir(), "sh", "-c", "echo $$ > "+pidFile+"; sleep 60")
		done <- err
	}()
	var pid int
	for end := time.Now().Add(10 * time.Second); pid == 0 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		b, _ := os.ReadFile(pidFile)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	if pid == 0 {
		t.Fatal("the command did not start")
	}
	sid, _, errno := syscall.Syscall(syscall.SYS_GETSID, uintptr(pid), 0, 0)
	if errno != 0 || int(sid) != pid {
		t.Errorf("session = %d (%v), want its own, %d", sid, errno, pid)
	}
	cancel()
	<-done
}
