package deploy

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/us/deploq/internal/config"
)

func TestLimitedWriter_KeepsTheEndAndNeverShortWrites(t *testing.T) {
	for _, chunk := range []int{1, 7, 64, 100, 1000} {
		w := &limitedWriter{limit: 64}
		in := strings.Repeat("0123456789", 50) + "the last line"
		for rest := in; len(rest) > 0; {
			p := rest[:min(chunk, len(rest))]
			n, err := w.Write([]byte(p))
			if n != len(p) || err != nil {
				t.Fatalf("chunk %d: Write = (%d, %v), want (%d, nil)", chunk, n, err, len(p))
			}
			rest = rest[len(p):]
		}
		if got, want := w.String(), in[len(in)-64:]; got != want {
			t.Errorf("chunk %d: kept %q, want %q", chunk, got, want)
		}
	}
}

func TestLimitedWriter_BelowTheLimitKeepsAll(t *testing.T) {
	w := &limitedWriter{limit: 64}
	in := strings.Repeat("x", 64)
	if _, err := w.Write([]byte(in)); err != nil {
		t.Fatal(err)
	}
	if w.String() != in {
		t.Errorf("kept %q, want all of it", w.String())
	}
}

// The first short write puts the following chunks off the limit, as the output
// of a real build is.
const printOverTheLimit = `echo start; sleep 0.1; yes 'a line of build output' | head -n 100000; echo the last line; touch finished`

func TestRunCommand_LongOutputIsNotAFailure(t *testing.T) {
	dir := t.TempDir()
	stdout, _, err := runCommand(context.Background(), dir, "sh", "-c", "set -e; "+printOverTheLimit)
	if err != nil {
		t.Fatalf("a command that exits 0 failed: %v", err)
	}
	if !strings.HasSuffix(stdout, "the last line\n") {
		t.Errorf("output does not end with the last line: %q", stdout[max(0, len(stdout)-40):])
	}
	if _, err := os.Stat(filepath.Join(dir, "finished")); err != nil {
		t.Errorf("the last step did not run: %v", err)
	}
}

func TestRunDeployCommand_LongOutputIsNotAFailure(t *testing.T) {
	for _, redirect := range []string{"", " >&2"} {
		dir := t.TempDir()
		d := New(&config.Config{})
		p := &config.ProjectConfig{Path: dir, DeployCommand: "set -e; { " + printOverTheLimit + "; }" + redirect}
		if r := d.runDeployCommand(context.Background(), "p", p, "abc1234"); r.Err != nil {
			t.Errorf("redirect %q: a command that exits 0 failed: %v", redirect, r.Err)
		}
		if _, err := os.Stat(filepath.Join(dir, "finished")); err != nil {
			t.Errorf("redirect %q: the last step did not run: %v", redirect, err)
		}
	}
}
