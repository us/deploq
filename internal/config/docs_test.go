package config

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

var (
	yamlBlock = regexp.MustCompile("(?s)```yaml\n(.*?)```")
	heredoc   = regexp.MustCompile(`(?s)deploq\.yaml << 'EOF'\n(.*?\n)EOF`)
	envName   = regexp.MustCompile(`\$\{?([A-Z_][A-Z0-9_]*)`)
)

// documentedConfigs returns every config shown in the README, the docs and the
// examples, by file and position.
func documentedConfigs(t *testing.T) map[string]string {
	t.Helper()
	root := filepath.Join("..", "..")
	files := []string{filepath.Join(root, "README.md"), filepath.Join(root, "README.zh-CN.md")}
	for _, pattern := range []string{"docs/pages/*.md", "examples/*.yaml"} {
		more, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, more...)
	}
	configs := map[string]string{}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		name := strings.TrimPrefix(file, root+string(filepath.Separator))
		if strings.HasSuffix(file, ".yaml") {
			configs[name] = string(raw)
			continue
		}
		blocks := append(yamlBlock.FindAllStringSubmatch(string(raw), -1), heredoc.FindAllStringSubmatch(string(raw), -1)...)
		for i, b := range blocks {
			if strings.Contains(b[1], "projects:") {
				configs[name+"#"+string(rune('1'+i))] = b[1]
			}
		}
	}
	if len(configs) < 8 {
		t.Fatalf("found only %d documented configs; does the pattern still match?", len(configs))
	}
	return configs
}

// unsetHookVars makes sure the variables deploq gives to commands are not set,
// as on a server. They are set when the tests run inside a deploq command.
func unsetHookVars(t *testing.T) {
	t.Helper()
	for _, name := range hookVars {
		t.Setenv(name, "") // restores the old value at the end
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
}

// completeFragment adds the required settings that a partial example leaves out.
func completeFragment(t *testing.T, text string) string {
	t.Helper()
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatal(err)
	}
	fill := func(m map[string]any, key, value string) {
		if _, ok := m[key]; !ok {
			m[key] = value
		}
	}
	fill(doc, "listen", ":9090")
	for _, p := range doc["projects"].(map[string]any) {
		project := p.(map[string]any)
		fill(project, "path", "/srv/app")
		fill(project, "branch", "main")
		fill(project, "secret", "0123456789abcdef")
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func loadText(t *testing.T, text string) (*Config, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "deploq.yaml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}

func TestDocumentedConfigsLoad(t *testing.T) {
	for name, text := range documentedConfigs(t) {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(text, "listen:") {
				text = completeFragment(t, text)
			}
			for _, m := range envName.FindAllStringSubmatch(text, -1) {
				t.Setenv(m[1], "0123456789abcdef")
			}
			unsetHookVars(t) // last: an example may name them, a reader does not set them
			cfg, err := loadText(t, text)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if err := cfg.Validate(); err != nil {
				t.Fatalf("Validate: %v", err)
			}
		})
	}
}

func TestDocumentedFailureHookSendsTheProject(t *testing.T) {
	got := make(chan string, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got <- string(body)
	}))
	defer srv.Close()

	hooks := 0
	for name, text := range documentedConfigs(t) {
		if !strings.Contains(text, "on_failure:") || !strings.Contains(text, "SLACK_WEBHOOK") {
			continue
		}
		hooks++
		if !strings.Contains(text, "listen:") {
			text = completeFragment(t, text)
		}
		for _, m := range envName.FindAllStringSubmatch(text, -1) {
			t.Setenv(m[1], "0123456789abcdef")
		}
		t.Setenv("SLACK_WEBHOOK", srv.URL)
		unsetHookVars(t)
		cfg, err := loadText(t, text)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for _, p := range cfg.Projects {
			if p.OnFailure == "" {
				continue
			}
			cmd := exec.Command("sh", "-c", p.OnFailure)
			cmd.Env = append(os.Environ(), "DEPLOQ_PROJECT=the-project", "DEPLOQ_STEP=the-step")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%s: hook failed: %v\n%s", name, err, out)
				continue
			}
			var message struct{ Text string }
			sent := ""
			select {
			case sent = <-got:
			default: // curl has returned, so a message would be here
			}
			if err := json.Unmarshal([]byte(sent), &message); err != nil {
				t.Errorf("%s: sent %q, which is not JSON: %v", name, sent, err)
			} else if !strings.Contains(message.Text, "the-project") {
				t.Errorf("%s: sent %q, without the project name", name, message.Text)
			}
		}
	}
	if hooks == 0 {
		t.Fatal("no documented hook found")
	}
}

func TestLoad_HookVariablesAreLeftForTheShell(t *testing.T) {
	const text = `listen: ":1"
projects:
  app:
    path: /srv/app
    branch: main
    secret: "0123456789abcdef"
    on_failure: "echo $DEPLOQ_PROJECT ${DEPLOQ_STEP}$DEPLOQ_SHA $$HOME"
`
	unsetHookVars(t)
	cfg, err := loadText(t, text)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := cfg.Projects["app"].OnFailure, "echo ${DEPLOQ_PROJECT} ${DEPLOQ_STEP}${DEPLOQ_SHA} $HOME"; got != want {
		t.Errorf("on_failure = %q, want %q", got, want)
	}

	t.Setenv("DEPLOQ_PROJECT", "set-by-hand")
	cfg, err = loadText(t, text)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Projects["app"].OnFailure; !strings.HasPrefix(got, "echo set-by-hand ") {
		t.Errorf("on_failure = %q, want a variable that is set to be expanded", got)
	}
}

// A missing secret must stop the start. Left as written, it would be a secret
// that everybody knows.
func TestLoad_MissingSecretStillFails(t *testing.T) {
	_, err := loadText(t, `listen: ":1"
projects:
  app:
    path: /srv/app
    branch: main
    secret: "${DEPLOQ_SECRET_NOT_SET_ANYWHERE}"
`)
	if err == nil || !strings.Contains(err.Error(), "DEPLOQ_SECRET_NOT_SET_ANYWHERE") {
		t.Fatalf("err = %v, want the missing variable named", err)
	}
}

// The same holds for the names that deploq leaves for its commands, when they
// stand in a setting that no shell expands.
func TestLoad_HookVariableOutsideACommandFails(t *testing.T) {
	unsetHookVars(t)
	for _, setting := range []string{`secret: "$DEPLOQ_PROJECT"`, `path: "/srv/${DEPLOQ_PROJECT}"`, `required_check_names: ["$DEPLOQ_STEP"]`} {
		_, err := loadText(t, "listen: \":1\"\nprojects:\n  app:\n    "+setting+"\n")
		if err == nil || !strings.Contains(err.Error(), "DEPLOQ_") {
			t.Errorf("%s: err = %v, want the variable named", setting, err)
		}
	}
}

func TestLoad_EmptyProjectIsAnError(t *testing.T) {
	_, err := loadText(t, "listen: \":1\"\nprojects:\n  app:\n")
	if err == nil || !strings.Contains(err.Error(), `"app"`) {
		t.Fatalf("err = %v, want the empty project named", err)
	}
}

func TestUnknownKeys(t *testing.T) {
	const text = `listen: ":1"
projects:
  app:
    path: /srv/app
    on_falure: "true"
`
	got := unknownKeys(text)
	if len(got) != 1 || !strings.Contains(got[0], "on_falure") || !strings.Contains(got[0], "line 5") {
		t.Errorf("unknownKeys = %q, want on_falure with its line", got)
	}
	if got := unknownKeys(text + "    deploy_timeout: ${TIMEOUT}\n"); len(got) != 1 {
		t.Errorf("unknownKeys = %q, want nothing about a duration in a variable", got)
	}
	if got := unknownKeys(strings.Replace(text, "on_falure", "on_failure", 1)); len(got) != 0 {
		t.Errorf("unknownKeys = %q for a correct config", got)
	}
}

func TestLoad_WarningShowsNoSecret(t *testing.T) {
	var log bytes.Buffer
	old := slog.Default()
	t.Cleanup(func() { slog.SetDefault(old) })
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))

	t.Setenv("DEPLOQ_SECRET_APP", "0123456789abcdef")
	for _, app := range []string{"{path: /srv/app, secret:${DEPLOQ_SECRET_APP}}", "{path: /srv/app, secrt: \"${DEPLOQ_SECRET_APP}\"}"} {
		if _, err := loadText(t, "projects:\n  app: "+app+"\n"); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Contains(log.String(), "0123456789abcdef") || !strings.Contains(log.String(), "secrt") {
		t.Errorf("log = %s, want the key and not the secret", log.String())
	}
}
