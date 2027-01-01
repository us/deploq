package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestDeploy_InterruptEndsItsCommands(t *testing.T) {
	dir := t.TempDir()
	up, app := filepath.Join(dir, "up"), filepath.Join(dir, "app")
	for _, args := range [][]string{
		{"init", "-q", "-b", "main", up},
		{"-C", up, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "one"},
		{"clone", "-q", up, app},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	started, cleaned := filepath.Join(dir, "started"), filepath.Join(dir, "cleaned")
	conf := filepath.Join(dir, "deploq.yaml")
	text := fmt.Sprintf(`listen: ":1"
projects:
  app:
    path: %s
    branch: main
    secret: 0123456789abcdef
    deploy_command: "trap 'touch %s; exit 1' TERM; touch %s; while :; do sleep 0.1; done"
`, app, cleaned, started)
	if err := os.WriteFile(conf, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	oldArgs := os.Args
	t.Cleanup(func() { os.Args = oldArgs })
	os.Args = []string{"deploq", "deploy", "-config", conf, "app"}

	done := make(chan error, 1)
	go func() { done <- runDeploy() }()
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the deploy command did not start")
		}
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Error("an interrupted deploy counts as successful")
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the deploy goes on after the interrupt")
	}
	if _, err := os.Stat(cleaned); err != nil {
		t.Error("the command was not asked to end")
	}
}
