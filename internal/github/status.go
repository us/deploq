package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

// maxRefusals is how often in a row GitHub may refuse the question before the gate
// gives up. Not once: it can take a moment until GitHub knows a new commit.
const maxRefusals = 3

// perPage caps check-runs pagination page size (GitHub max is 100).
const perPage = 100

var defaultBackoff = []time.Duration{0, 10 * time.Second, 20 * time.Second, 30 * time.Second}

var linkNextRe = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// StatusChecker polls the GitHub check-runs API to gate a deploy on CI.
//
// It queries the check-runs API (what GitHub Actions writes to), NOT the legacy
// combined commit-status API (which Actions never populates — that endpoint
// returns an eternal "pending"/total_count:0 for an Actions-only repo).
type StatusChecker struct {
	client  *http.Client
	token   string
	baseURL string
	backoff []time.Duration // overridable for testing
}

// NewStatusChecker creates a StatusChecker with the given GitHub token.
func NewStatusChecker(token string) *StatusChecker {
	return &StatusChecker{
		client:  &http.Client{Timeout: 10 * time.Second},
		token:   token,
		baseURL: "https://api.github.com",
		backoff: slices.Clone(defaultBackoff),
	}
}

type checkRun struct {
	Name       string `json:"name"`
	Status     string `json:"status"`     // queued | in_progress | completed
	Conclusion string `json:"conclusion"` // set only when status==completed
	ID         int64  `json:"id"`
	StartedAt  string `json:"started_at"`
}

type checkRunsResponse struct {
	TotalCount int        `json:"total_count"`
	CheckRuns  []checkRun `json:"check_runs"`
}

// WaitForSuccess polls the check-runs for `sha` until every gated check
// (required) has completed successfully, or a required check fails, or it times
// out. `required` is the allowlist of check-run names that gate the deploy; only
// those are evaluated — any other check (e.g. an SEO-ping job) is ignored, so an
// unrelated flake can never block a deploy.
//
// Two timeouts, both consumed from the same wall clock:
//   - discoveryTimeout: how long to wait for ALL required checks to first APPEAR.
//     A commit that never spawns the gated workflow would otherwise wait forever;
//     instead it fails closed once discovery elapses (naming the missing checks).
//   - maxWait: the overall budget (discoveryTimeout is nested inside it).
//
// An outage of GitHub, a network error or a rate limit says nothing about the
// commit, so it only uses up maxWait. A refusal (a wrong token, an unknown
// repository) ends the wait after maxRefusals in a row.
//
// Success requires, for EACH required name: present, status==completed, and
// conclusion=="success" — strictly success. skipped/neutral/cancelled/stale/
// timed_out/action_required/startup_failure and any unknown value fail closed:
// a gated check must really pass, never be waved through by a skip.
func (sc *StatusChecker) WaitForSuccess(ctx context.Context, owner, repo, sha string, required []string, discoveryTimeout, maxWait time.Duration) error {
	// Defense in depth: an empty allowlist would make allRequiredGreen vacuously
	// true and wave every deploy through. config.Validate() already rejects this,
	// but the gate must never silently pass on a misconfiguration.
	if len(required) == 0 {
		return fmt.Errorf("no required check names configured for %s", sha)
	}
	start := time.Now()
	deadline := start.Add(maxWait)
	discoveryDeadline := start.Add(discoveryTimeout)
	refusals := 0
	answered := false // GitHub has told the state of the checks at least once
	var lastErr error // of the last poll, nil if it was answered

	for i := 0; ; i++ {
		if time.Now().After(deadline) {
			if !answered && lastErr != nil {
				return fmt.Errorf("fetching check-runs for %s: no answer within status_check_max_wait (%s): %w", sha, maxWait, lastErr)
			}
			err := fmt.Errorf("CI wait timed out after %s for %s (required: %s)", maxWait, sha, strings.Join(required, ", "))
			if lastErr != nil {
				err = fmt.Errorf("%w; the last poll failed: %w", err, lastErr)
			}
			return err
		}

		var wait time.Duration
		if i < len(sc.backoff) {
			wait = sc.backoff[i]
		} else {
			wait = 30 * time.Second
		}
		if wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}

		runs, err := sc.fetchCheckRuns(ctx, owner, repo, sha)
		if err != nil {
			lastErr = err
			if isRefusal(err) {
				refusals++
			} else {
				refusals = 0
			}
			if refusals >= maxRefusals {
				return fmt.Errorf("fetching check-runs (after %d retries): %w", refusals, err)
			}
			slog.Warn("error fetching check-runs, will retry", "sha", sha, "error", err)
			continue
		}
		refusals, lastErr, answered = 0, nil, true

		latest := latestByName(runs)

		// Any required check that has FAILED is terminal — fail closed now.
		for _, name := range required {
			r, ok := latest[name]
			if ok && r.Status == "completed" && r.Conclusion != "success" {
				return fmt.Errorf("CI red: required check %q concluded %q for %s", name, r.Conclusion, sha)
			}
		}

		// All required present AND completed AND success → pass.
		if allRequiredGreen(required, latest) {
			return nil
		}

		// Not all green yet. If any required check is still MISSING and discovery
		// has elapsed, fail closed (the workflow likely never triggered for this
		// SHA — a path filter, a disabled workflow, or a webhook problem).
		if missing := missingRequired(required, latest); len(missing) > 0 && time.Now().After(discoveryDeadline) {
			return fmt.Errorf("CI discovery timeout: required check(s) %s never appeared within %s for %s",
				strings.Join(missing, ", "), discoveryTimeout, sha)
		}
		// else: keep polling (checks present but still running, or discovery window open).
		slog.Info("waiting on CI", "sha", sha, "seen", checkSummary(latest), "required", required)
	}
}

// latestByName picks, per check-run name, the newest run (a re-run creates a new
// row with the same name; the newest by started_at, tie-broken by id, wins).
func latestByName(runs []checkRun) map[string]checkRun {
	out := make(map[string]checkRun, len(runs))
	for _, r := range runs {
		cur, ok := out[r.Name]
		if !ok || newer(r, cur) {
			out[r.Name] = r
		}
	}
	return out
}

func newer(a, b checkRun) bool {
	if a.StartedAt != b.StartedAt {
		return a.StartedAt > b.StartedAt // ISO-8601 sorts lexically
	}
	return a.ID > b.ID
}

func allRequiredGreen(required []string, latest map[string]checkRun) bool {
	for _, name := range required {
		r, ok := latest[name]
		if !ok || r.Status != "completed" || r.Conclusion != "success" {
			return false
		}
	}
	return true
}

func missingRequired(required []string, latest map[string]checkRun) []string {
	var missing []string
	for _, name := range required {
		if _, ok := latest[name]; !ok {
			missing = append(missing, name)
		}
	}
	return missing
}

func checkSummary(latest map[string]checkRun) string {
	parts := make([]string, 0, len(latest))
	for name, r := range latest {
		state := r.Status
		if r.Status == "completed" {
			state = r.Conclusion
		}
		parts = append(parts, name+"="+state)
	}
	slices.Sort(parts)
	return strings.Join(parts, " ")
}

// apiError is an answer of GitHub other than 200.
type apiError struct {
	status      int
	rateLimited bool
	body        string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("GitHub API returned %d: %s", e.status, e.body)
}

// isRefusal reports whether asking again is unlikely to help: a 4xx that is not a
// rate limit.
func isRefusal(err error) bool {
	var e *apiError
	return errors.As(err, &e) && e.status < 500 && !e.rateLimited
}

// isRateLimit reports whether GitHub refused only because of too many requests. It
// says so with 429, or with 403 and a header or only the message.
func isRateLimit(resp *http.Response, body string) bool {
	return resp.StatusCode == http.StatusTooManyRequests ||
		resp.StatusCode == http.StatusForbidden &&
			(resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("Retry-After") != "" ||
				strings.Contains(strings.ToLower(body), "rate limit"))
}

// fetchCheckRuns lists every check-run for a ref, following pagination so a repo
// with many jobs is not silently truncated to the first page.
func (sc *StatusChecker) fetchCheckRuns(ctx context.Context, owner, repo, sha string) ([]checkRun, error) {
	url := fmt.Sprintf("%s/repos/%s/%s/commits/%s/check-runs?per_page=%d", sc.baseURL, owner, repo, sha, perPage)
	var all []checkRun

	for url != "" {
		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		if sc.token != "" {
			req.Header.Set("Authorization", "Bearer "+sc.token)
		}

		resp, err := sc.client.Do(req)
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("reading response: %w", err)
		}
		if resp.StatusCode != http.StatusOK {
			errBody := string(body)
			if len(errBody) > 200 {
				errBody = errBody[:200] + "...(truncated)"
			}
			return nil, &apiError{status: resp.StatusCode, rateLimited: isRateLimit(resp, string(body)), body: errBody}
		}

		var page checkRunsResponse
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, fmt.Errorf("parsing check-runs response: %w", err)
		}
		all = append(all, page.CheckRuns...)

		url = nextPageURL(resp.Header.Get("Link"))
	}
	return all, nil
}

// nextPageURL extracts the rel="next" URL from a GitHub Link header, or "".
func nextPageURL(link string) string {
	if link == "" {
		return ""
	}
	if m := linkNextRe.FindStringSubmatch(link); m != nil {
		return m[1]
	}
	return ""
}
