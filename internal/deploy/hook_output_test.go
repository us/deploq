package deploy

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/us/deploq/internal/config"
)

// failingDeploy runs command as the deploy_command of a real project and returns
// what its failure hook found in DEPLOQ_OUTPUT.
func failingDeploy(t *testing.T, command string) string {
	t.Helper()
	r := newTestRepo(t)
	seen := filepath.Join(t.TempDir(), "seen")
	p := &config.ProjectConfig{
		Path:          r.path,
		Branch:        "main",
		Secret:        "the-webhook-secret",
		DeployCommand: command,
		DeployTimeout: time.Minute,
		// The + tells an empty variable from a missing one.
		OnFailure: fmt.Sprintf(`printf %%s "${DEPLOQ_OUTPUT+set:}$DEPLOQ_OUTPUT" > %s`, seen),
	}
	d := New(&config.Config{Projects: map[string]*config.ProjectConfig{"p": p}})
	if res := d.runGuarded("p", p, ""); res.Err == nil {
		t.Fatal("the deploy did not fail")
	}
	got, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	out, ok := strings.CutPrefix(string(got), "set:")
	if !ok {
		t.Fatal("DEPLOQ_OUTPUT is missing")
	}
	return out
}

func TestFailureHook_GetsTheLastLinesInOrder(t *testing.T) {
	got := failingDeploy(t, `yes 'a line of build output' | head -n 100000
echo "error: no space left" >&2; echo "stopped at step 7"; exit 3`)

	if !strings.HasSuffix(got, "\nerror: no space left\nstopped at step 7") {
		t.Errorf("output ends with %q, want the last two lines in the order they were printed", got[max(0, len(got)-80):])
	}
	if len(got) > maxHookOutput+len(cutMark) || !strings.HasPrefix(got, cutMark+"a line") {
		t.Errorf("%d bytes that start with %q, want at most %d from the start of a line", len(got), got[:min(30, len(got))], maxHookOutput)
	}
}

func TestFailureHook_OutputIsEmptyWithoutOutput(t *testing.T) {
	if got := failingDeploy(t, "exit 1"); got != "" {
		t.Errorf("output = %q, want nothing", got)
	}
}

func TestFailureHook_OutputShowsNoKnownSecret(t *testing.T) {
	t.Setenv("REGISTRY_PASSWORD", "pa$$ word")
	t.Setenv("DEPLOY_KEY", "first-line-of-key\r\nsecond-line-of-key ")
	t.Setenv("SLACK_WEBHOOK", "https://hooks.example.com/abc")
	t.Setenv("SHORT_TOKEN", "none")
	// Another secret is its beginning: no end of it may stay.
	t.Setenv("LONG_TOKEN", "the-webhook-secret-and-more")

	got := failingDeploy(t, `echo "login $REGISTRY_PASSWORD"; echo "$DEPLOY_KEY" | tr -d "\r "; echo "post $SLACK_WEBHOOK"
echo "the-webhook-secret"; echo "$LONG_TOKEN"; echo "clone https://user:hunt@er2@example.com/a.git"; echo "cache: none"; exit 1`)

	want := `login [REDACTED]
[REDACTED]
[REDACTED]
post [REDACTED]
[REDACTED]
[REDACTED]
clone https://[REDACTED]@example.com/a.git
cache: none`
	if got != want {
		t.Errorf("output:\n%s\nwant:\n%s", got, want)
	}
}

func TestHookOutput(t *testing.T) {
	for name, tt := range map[string]struct{ in, want string }{
		"nul and broken UTF-8": {"a\x00b\xffc", "abc"},
		"one long line":        {strings.Repeat("x", maxHookOutput+10), cutMark + strings.Repeat("x", maxHookOutput)},
		"cut inside a letter":  {"ü" + strings.Repeat("x", maxHookOutput-1), cutMark + strings.Repeat("x", maxHookOutput-1)},
	} {
		if got := hookOutput(tt.in, nil); got != tt.want {
			t.Errorf("%s: got %d bytes %.40q, want %d bytes %.40q", name, len(got), got, len(tt.want), tt.want)
		}
	}
}

func TestDeploy_LogHidesAPasswordInAURLOfACommand(t *testing.T) {
	log := captureLog(t)
	p := &config.ProjectConfig{
		Path: newTestRepo(t).path, Branch: "main", DeployTimeout: time.Minute,
		DeployCommand: "echo deploy https://user:hunter22@example.com/a.git; exit 1",
		OnFailure:     "echo hook https://user:hunter22@example.com/b.git; exit 1",
	}
	New(&config.Config{}).runGuarded("p", p, "")

	s := log()
	for _, want := range []string{"deploy https://[REDACTED]@example.com/a.git", "hook https://[REDACTED]@example.com/b.git"} {
		if !strings.Contains(s, `output="`+want) {
			t.Errorf("the log has no output %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "hunter22") {
		t.Errorf("the password is in the log:\n%s", s)
	}
}
