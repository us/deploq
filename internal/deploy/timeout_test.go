package deploy

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/us/deploq/internal/config"
)

// timedOut runs command as a deploy with a limit of two seconds. Inside it, $DIR is
// a folder for its files. It returns that folder and the error the hook has seen.
func timedOut(t *testing.T, command string) (dir, hookError string) {
	t.Helper()
	r := newTestRepo(t)
	dir = t.TempDir()
	p := &config.ProjectConfig{
		Path: r.path, Branch: "main", DeployTimeout: 2 * time.Second,
		DeployCommand: "DIR=" + dir + "\n" + command,
		OnFailure:     fmt.Sprintf(`printf %%s "$DEPLOQ_ERROR" > %s/alert`, dir),
	}
	d := New(&config.Config{Projects: map[string]*config.ProjectConfig{"p": p}})
	if res := d.runGuarded("p", p, ""); res.Step != "deploy_command" || res.Err == nil {
		t.Errorf("result = %s, %v, want a failed deploy_command", res.Step, res.Err)
	}
	return dir, read(t, filepath.Join(dir, "alert"))
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Error(err)
	}
	return strings.TrimSpace(string(b))
}

func setGrace(t *testing.T, term, kill time.Duration) {
	t.Helper()
	oldTerm, oldKill := termGrace, killGrace
	t.Cleanup(func() { termGrace, killGrace = oldTerm, oldKill })
	termGrace, killGrace = term, kill
}

// gone fails the test if the process whose PID is in file still runs.
func gone(t *testing.T, file string) {
	t.Helper()
	pid, err := strconv.Atoi(read(t, file))
	if err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(2 * time.Second); syscall.Kill(pid, 0) == nil; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			syscall.Kill(pid, syscall.SIGKILL)
			t.Fatalf("process %d was left behind", pid)
		}
	}
}

// The script is a child of the shell that deploq starts. That shell dies at once,
// so this also shows that the pipe of the output stays open for the cleanup.
func TestTimeout_LetsTheScriptCleanUp(t *testing.T) {
	setGrace(t, 20*time.Second, 200*time.Millisecond)
	for name, redirect := range map[string]string{"with output": "", "without output": " >/dev/null 2>&1"} {
		t.Run(name, func(t *testing.T) {
			dir, alert := timedOut(t, `cat > $DIR/deploy.sh <<'X'
trap 'sleep 1; echo cleaning up && echo old version is back > '$1'/cleanup; exit 0' TERM
echo $$ > $1/pid
i=0; while [ $i -lt 600 ]; do i=$((i+1)); sleep 0.05; done
X
sh $DIR/deploy.sh $DIR`+redirect+`
echo not reached`)
			if got := read(t, filepath.Join(dir, "cleanup")); got != "old version is back" {
				t.Errorf("cleanup = %q", got)
			}
			if !strings.HasPrefix(alert, "deploy_timeout reached (2s): ") {
				t.Errorf("the hook was told %q", alert)
			}
			gone(t, filepath.Join(dir, "pid"))
		})
	}
}

func TestTimeout_KillsAScriptThatDoesNotEnd(t *testing.T) {
	setGrace(t, 500*time.Millisecond, 200*time.Millisecond)
	start := time.Now()
	dir, alert := timedOut(t, `trap '' TERM
(trap '' TERM; i=0; while [ $i -lt 600 ]; do i=$((i+1)); sleep 0.05; done) >/dev/null 2>&1 &
echo $! > $DIR/pid
i=0; while [ $i -lt 600 ]; do i=$((i+1)); sleep 0.05; done`)
	if took := time.Since(start); took > 8*time.Second {
		t.Errorf("it took %s", took)
	}
	if want := "deploy_timeout reached (2s): signal: killed"; alert != want {
		t.Errorf("the hook was told %q, want %q", alert, want)
	}
	gone(t, filepath.Join(dir, "pid"))
}

func TestTimeout_EndsAtOnceWithoutACleanup(t *testing.T) {
	setGrace(t, 20*time.Second, 200*time.Millisecond)
	start := time.Now()
	_, alert := timedOut(t, "sleep 30")
	if took := time.Since(start); took > 8*time.Second {
		t.Errorf("it took %s", took)
	}
	if want := "deploy_timeout reached (2s): signal: terminated"; alert != want {
		t.Errorf("the hook was told %q, want %q", alert, want)
	}
}
