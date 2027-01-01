package deploy

import (
	"cmp"
	"os"
	"regexp"
	"slices"
	"strings"
)

const (
	// maxHookOutput fits into a chat message.
	maxHookOutput = 2000
	cutMark       = "[...]\n"
	redacted      = "[REDACTED]"
	// minSecretLen keeps a value like "none" from blotting out ordinary words.
	minSecretLen = 6
)

var (
	secretEnvName = regexp.MustCompile(`(?i)(SECRET|TOKEN|PASSWORD|PASSWD|CREDENTIAL|WEBHOOK|_KEY$|_DSN$)`)
	urlUserinfo   = regexp.MustCompile(`://[^/\s@]+@`)
)

// secrets returns the values that must not leave the server in a notification:
// the webhook secrets and every variable of deploq whose name says what it is.
// It is a safety net: a secret that a script reads from elsewhere is not known.
func (d *Deployer) secrets() []string {
	var values []string
	for _, p := range d.cfg.Projects {
		values = append(values, p.Secret)
	}
	for _, kv := range os.Environ() {
		if name, value, _ := strings.Cut(kv, "="); secretEnvName.MatchString(name) {
			// Line by line: a key is rarely printed as a whole.
			values = append(values, strings.Split(value, "\n")...)
		}
	}
	for i, v := range values {
		values[i] = strings.TrimSpace(v)
	}
	values = slices.DeleteFunc(values, func(v string) bool { return len(v) < minSecretLen })
	// Longest first, so that no part of a secret is left when it contains another.
	slices.SortFunc(values, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	return values
}

// hideUserinfo is for output that goes into the log: git repeats a token that stands
// in the remote URL. Result.output stays as it is, because hookOutput first looks for
// whole secrets, which a hidden part would keep it from finding.
func hideUserinfo(s string) string {
	return urlUserinfo.ReplaceAllString(s, "://"+redacted+"@")
}

// hookOutput returns the end of output for the failure hook, without secrets. It
// removes them before it cuts, so that the cut cannot leave half of one.
func hookOutput(output string, secrets []string) string {
	for _, s := range secrets {
		output = strings.ReplaceAll(output, s, redacted)
	}
	output = hideUserinfo(output)
	output = strings.TrimSpace(strings.ToValidUTF8(strings.ReplaceAll(output, "\x00", ""), ""))
	if len(output) <= maxHookOutput {
		return output
	}
	tail := output[len(output)-maxHookOutput:]
	if _, rest, ok := strings.Cut(tail, "\n"); ok {
		tail = rest
	}
	return cutMark + strings.ToValidUTF8(tail, "")
}
