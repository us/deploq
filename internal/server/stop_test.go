package server

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/us/deploq/internal/deploy"
)

// stopServer runs a real server whose deploy lasts until gate exists, and returns
// its URL, the file each deploy writes a line to, and what ListenAndServe returns.
// The deploy command begins with first.
func stopServer(t *testing.T, first string) (url, runs, gate string, done chan error) {
	t.Helper()
	dir := t.TempDir()
	runs, gate = filepath.Join(dir, "runs"), filepath.Join(dir, "gate")
	setup := exec.Command("sh", "-ec", `git init -q --bare -b main origin.git
git clone -q origin.git app 2>/dev/null; cd app; git checkout -q -b main
git -c user.name=t -c user.email=t@example.com commit -q --allow-empty -m one; git push -q origin main`)
	setup.Dir = dir
	setup.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if out, err := setup.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()

	cfg := testConfig()
	cfg.Listen = addr
	p := cfg.Projects["test-app"]
	p.Path = filepath.Join(dir, "app")
	p.DeployCommand = first + fmt.Sprintf("echo run >> %s; i=0; while [ ! -e %s ] && [ $i -lt 1000 ]; do i=$((i+1)); sleep 0.02; done", runs, gate)
	t.Cleanup(func() { os.WriteFile(gate, nil, 0o600) })

	done = make(chan error, 1)
	srv := New(cfg, deploy.New(cfg))
	go func() { done <- srv.ListenAndServe() }()
	url = "http://" + addr
	eventually(t, "the server answers", func() bool { code, _ := get(url + "/health"); return code == http.StatusOK })
	return url, runs, gate, done
}

func get(url string) (int, string) {
	resp, err := http.Get(url)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("not within 10 seconds: %s", what)
		}
	}
}

func send(t *testing.T, url, sha string) int {
	t.Helper()
	req, _ := http.NewRequest("POST", url+"/webhook/test-app", strings.NewReader(`{"ref":"main","sha":"`+sha+`"}`))
	req.Header.Set("X-Deploq-Token", testConfig().Projects["test-app"].Secret)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func signalSelf(t *testing.T) {
	t.Helper()
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
}

func runCount(runs string) int {
	b, _ := os.ReadFile(runs)
	return strings.Count(string(b), "run")
}

func stopped(t *testing.T, done chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("the server ended with %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the server still runs")
	}
}

func TestSignal_FinishesTheRunningDeployOnly(t *testing.T) {
	url, runs, gate, done := stopServer(t, "")
	send(t, url, strings.Repeat("a", 40))
	eventually(t, "the deploy runs", func() bool { return runCount(runs) == 1 })
	if code := send(t, url, strings.Repeat("b", 40)); code != http.StatusAccepted {
		t.Fatalf("the second webhook got %d", code)
	}

	signalSelf(t)
	eventually(t, "a webhook gets 503", func() bool { return send(t, url, strings.Repeat("c", 40)) == http.StatusServiceUnavailable })
	if code, body := get(url + "/status/test-app"); code != http.StatusOK || !strings.Contains(body, `"running"`) || strings.Contains(body, `"waiting"`) {
		t.Errorf("status during the stop: %d %s", code, body)
	}

	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	stopped(t, done)
	if n := runCount(runs); n != 1 {
		t.Errorf("%d deploys ran, want 1", n)
	}
	if code, body := get(url + "/health"); code != 0 {
		t.Errorf("the server still answers: %d %s", code, body)
	}
}

func TestSignal_SecondOneEndsTheRunningDeploy(t *testing.T) {
	url, runs, _, done := stopServer(t, "")
	send(t, url, strings.Repeat("a", 40))
	eventually(t, "the deploy runs", func() bool { return runCount(runs) == 1 })
	signalSelf(t)
	eventually(t, "a webhook gets 503", func() bool { return send(t, url, strings.Repeat("c", 40)) == http.StatusServiceUnavailable })
	signalSelf(t)
	stopped(t, done)
}

// The signal ends the whole process, so a copy of the test binary runs the server.
func TestSignal_ThirdOneEndsDeploqItself(t *testing.T) {
	const inCopy = "DEPLOQ_TEST_THIRD_SIGNAL"
	if os.Getenv(inCopy) != "" {
		url, runs, _, _ := stopServer(t, "trap '' TERM; ")
		send(t, url, strings.Repeat("a", 40))
		eventually(t, "the deploy runs", func() bool { return runCount(runs) == 1 })
		for range 100 {
			signalSelf(t)
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("deploq still runs")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$")
	cmd.Env = append(os.Environ(), inCopy+"=1", "TMPDIR="+t.TempDir())
	out, err := cmd.CombinedOutput()
	if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); !ok || !ws.Signaled() || ws.Signal() != syscall.SIGTERM {
		t.Errorf("deploq ended with %v, want it ended by the signal\n%s", err, out)
	}
}
