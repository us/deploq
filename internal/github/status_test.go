package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testChecker(token string, url string) *StatusChecker {
	sc := NewStatusChecker(token)
	sc.baseURL = url
	// A short real wait: with none, a test that polls until a timeout used up every slot and
	// fell back to the real 30s.
	sc.backoff = slices.Repeat([]time.Duration{time.Millisecond}, 1000)
	return sc
}

// crJSON builds a check-runs API body from (name, status, conclusion) triples.
func crJSON(runs ...checkRun) string {
	body := checkRunsResponse{TotalCount: len(runs), CheckRuns: runs}
	b, _ := json.Marshal(body)
	return string(b)
}

func run(name, status, conclusion string) checkRun {
	return checkRun{Name: name, Status: status, Conclusion: conclusion, ID: 1, StartedAt: "2026-07-17T00:00:00Z"}
}

var allowlist = []string{"verify", "team-integration", "build"}

func waitFast(sc *StatusChecker, ctx context.Context, required []string, maxWait time.Duration) error {
	// discovery nested well inside maxWait
	disc := maxWait / 2
	if disc <= 0 {
		disc = maxWait
	}
	return sc.WaitForSuccess(ctx, "owner", "repo", "abc123", required, disc, maxWait)
}

func TestWait_AllGreen(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, crJSON(
			run("verify", "completed", "success"),
			run("team-integration", "completed", "success"),
			run("build", "completed", "success"),
			run("indexnow-notify", "completed", "failure"), // non-allowlist failure — ignored
		))
	}))
	defer srv.Close()
	if err := waitFast(testChecker("t", srv.URL), context.Background(), allowlist, 30*time.Second); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWait_NonAllowlistFailureIgnored(t *testing.T) {
	// Proves F16: a red indexnow-notify must NOT block when the allowlist is green.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, crJSON(
			run("verify", "completed", "success"),
			run("team-integration", "completed", "success"),
			run("build", "completed", "success"),
			run("indexnow-notify", "completed", "failure"),
			run("scorecard", "completed", "cancelled"),
		))
	}))
	defer srv.Close()
	if err := waitFast(testChecker("t", srv.URL), context.Background(), allowlist, 30*time.Second); err != nil {
		t.Fatalf("non-allowlist failures must be ignored, got: %v", err)
	}
}

func TestWait_RequiredFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, crJSON(
			run("verify", "completed", "success"),
			run("team-integration", "completed", "failure"),
			run("build", "completed", "success"),
		))
	}))
	defer srv.Close()
	err := waitFast(testChecker("t", srv.URL), context.Background(), allowlist, 30*time.Second)
	if err == nil {
		t.Fatal("expected error for a red required check")
	}
}

func TestWait_SkippedRequiredFailsClosed(t *testing.T) {
	// A gated job reporting completed/skipped must NOT satisfy the gate.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, crJSON(
			run("verify", "completed", "success"),
			run("team-integration", "completed", "skipped"),
			run("build", "completed", "success"),
		))
	}))
	defer srv.Close()
	if err := waitFast(testChecker("t", srv.URL), context.Background(), allowlist, 30*time.Second); err == nil {
		t.Fatal("expected fail-closed on a skipped required check")
	}
}

func TestWait_StaleRequiredFailsClosed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, crJSON(
			run("verify", "completed", "success"),
			run("team-integration", "completed", "stale"),
			run("build", "completed", "success"),
		))
	}))
	defer srv.Close()
	if err := waitFast(testChecker("t", srv.URL), context.Background(), allowlist, 30*time.Second); err == nil {
		t.Fatal("expected fail-closed on a stale required check")
	}
}

func TestWait_RunningThenGreen(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if n <= 2 {
			fmt.Fprint(w, crJSON(
				run("verify", "in_progress", ""),
				run("team-integration", "queued", ""),
				run("build", "completed", "success"),
			))
			return
		}
		fmt.Fprint(w, crJSON(
			run("verify", "completed", "success"),
			run("team-integration", "completed", "success"),
			run("build", "completed", "success"),
		))
	}))
	defer srv.Close()
	if err := waitFast(testChecker("t", srv.URL), context.Background(), allowlist, 2*time.Minute); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls.Load() != 3 {
		t.Errorf("expected 3 polls, got %d", calls.Load())
	}
}

func TestWait_DiscoveryTimeout_MissingCheck(t *testing.T) {
	// build never appears → discovery timeout fails closed.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, crJSON(
			run("verify", "completed", "success"),
			run("team-integration", "completed", "success"),
		))
	}))
	defer srv.Close()
	err := sc_wait(testChecker("t", srv.URL), 60*time.Millisecond, 30*time.Second)
	if err == nil || !strings.Contains(err.Error(), "discovery timeout: required check(s) build never") {
		t.Fatalf("expected a discovery timeout that names the missing check, got %v", err)
	}
}

func TestWait_EmptyChecksDiscoveryTimeout(t *testing.T) {
	// total_count:0 forever (the exact combined-status trap) → discovery timeout.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, crJSON())
	}))
	defer srv.Close()
	err := sc_wait(testChecker("t", srv.URL), 60*time.Millisecond, 30*time.Second)
	if err == nil || !strings.Contains(err.Error(), "discovery timeout") {
		t.Fatalf("expected a discovery timeout on empty check-runs, got %v", err)
	}
}

// sc_wait runs WaitForSuccess with explicit discovery+max timeouts.
func sc_wait(sc *StatusChecker, disc, max time.Duration) error {
	return sc.WaitForSuccess(context.Background(), "owner", "repo", "abc123", allowlist, disc, max)
}

func TestWait_DuplicateNameNewestWins(t *testing.T) {
	// An old failing run and a newer successful re-run of the same name: newest wins.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, crJSON(
			checkRun{Name: "verify", Status: "completed", Conclusion: "failure", ID: 1, StartedAt: "2026-07-17T00:00:00Z"},
			checkRun{Name: "verify", Status: "completed", Conclusion: "success", ID: 2, StartedAt: "2026-07-17T01:00:00Z"},
			run("team-integration", "completed", "success"),
			run("build", "completed", "success"),
		))
	}))
	defer srv.Close()
	if err := waitFast(testChecker("t", srv.URL), context.Background(), allowlist, 30*time.Second); err != nil {
		t.Fatalf("newest re-run should win, got: %v", err)
	}
}

func TestWait_Pagination(t *testing.T) {
	// verify+team-integration on page 1, build on page 2 via Link header.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "2" {
			fmt.Fprint(w, crJSON(run("build", "completed", "success")))
			return
		}
		w.Header().Set("Link", fmt.Sprintf(`<%s/x?page=2>; rel="next"`, "http://"+r.Host))
		fmt.Fprint(w, crJSON(
			run("verify", "completed", "success"),
			run("team-integration", "completed", "success"),
		))
	}))
	defer srv.Close()
	if err := waitFast(testChecker("t", srv.URL), context.Background(), allowlist, 30*time.Second); err != nil {
		t.Fatalf("paginated build check should be found, got: %v", err)
	}
}

func TestWait_Timeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, crJSON(
			run("verify", "in_progress", ""),
			run("team-integration", "in_progress", ""),
			run("build", "in_progress", ""),
		))
	}))
	defer srv.Close()
	// present-but-never-completing: not a discovery miss, must hit the overall maxWait.
	if err := sc_wait(testChecker("t", srv.URL), 1*time.Millisecond, 3*time.Millisecond); err == nil {
		t.Fatal("expected overall timeout for never-completing checks")
	}
}

func TestWait_ContextCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, crJSON(run("verify", "in_progress", "")))
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := waitFast(testChecker("t", srv.URL), ctx, allowlist, 1*time.Minute); err == nil {
		t.Fatal("expected error for cancelled context")
	}
}

func TestWait_AuthHeader(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth := r.Header.Get("Authorization"); auth != "Bearer my-gh-token" {
			t.Errorf("Authorization = %q, want Bearer my-gh-token", auth)
		}
		fmt.Fprint(w, crJSON(
			run("verify", "completed", "success"),
			run("team-integration", "completed", "success"),
			run("build", "completed", "success"),
		))
	}))
	defer srv.Close()
	if err := waitFast(testChecker("my-gh-token", srv.URL), context.Background(), allowlist, 30*time.Second); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWait_TransientErrorThenGreen(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) <= 2 {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, `{"message":"boom"}`)
			return
		}
		fmt.Fprint(w, crJSON(
			run("verify", "completed", "success"),
			run("team-integration", "completed", "success"),
			run("build", "completed", "success"),
		))
	}))
	defer srv.Close()
	if err := waitFast(testChecker("t", srv.URL), context.Background(), allowlist, 30*time.Second); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// An outage longer than three polls must not fail a good commit.
func TestWait_OutageThenGreen(t *testing.T) {
	answers := map[string]func(w http.ResponseWriter){
		"500": func(w http.ResponseWriter) { w.WriteHeader(http.StatusInternalServerError) },
		"502": func(w http.ResponseWriter) { w.WriteHeader(http.StatusBadGateway) },
		"429": func(w http.ResponseWriter) { w.WriteHeader(http.StatusTooManyRequests) },
		"403 without requests left": func(w http.ResponseWriter) {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.WriteHeader(http.StatusForbidden)
		},
		"403 with Retry-After": func(w http.ResponseWriter) {
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(http.StatusForbidden)
		},
		"403 with only the message": func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"message":"You have exceeded a secondary rate limit."}`)
		},
		"connection closed": func(http.ResponseWriter) { panic(http.ErrAbortHandler) },
	}
	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) <= 10 {
					answer(w)
					return
				}
				fmt.Fprint(w, crJSON(run("build", "completed", "success")))
			}))
			defer srv.Close()
			if err := waitFast(testChecker("t", srv.URL), context.Background(), []string{"build"}, 30*time.Second); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

// A failure hook looks for "wait timed out" to tell that CI was too slow, which an
// outage is not.
func TestWait_OutageUntilTheEndNamesIt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	err := waitFast(testChecker("t", srv.URL), context.Background(), allowlist, 100*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "fetching check-runs") || !strings.Contains(err.Error(), "502") || strings.Contains(err.Error(), "wait timed out") {
		t.Fatalf("error = %v, want one that names the 502", err)
	}
}

// CI that was too slow stays "wait timed out", also when GitHub fails at the end.
func TestWait_SlowCIThenOutageIsATimeout(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) > 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		fmt.Fprint(w, crJSON(run("build", "in_progress", "")))
	}))
	defer srv.Close()
	err := waitFast(testChecker("t", srv.URL), context.Background(), []string{"build"}, 100*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "wait timed out") || !strings.Contains(err.Error(), "502") {
		t.Fatalf("error = %v, want a timeout that also names the 502", err)
	}
}

func TestWait_RefusalGivesUp(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound} {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.WriteHeader(status)
		}))
		err := waitFast(testChecker("t", srv.URL), context.Background(), allowlist, 30*time.Second)
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), fmt.Sprint(status)) {
			t.Errorf("%d: error = %v, want one that names it", status, err)
		}
		if n := calls.Load(); n != maxRefusals {
			t.Errorf("%d: asked %d times, want %d", status, n, maxRefusals)
		}
	}
}

// Only refusals in a row end the wait: an outage or an answer between them starts
// the count again.
func TestWait_RefusalsNotInARowGoOn(t *testing.T) {
	for name, between := range map[string]func(w http.ResponseWriter){
		"outage": func(w http.ResponseWriter) { w.WriteHeader(http.StatusBadGateway) },
		"answer": func(w http.ResponseWriter) { fmt.Fprint(w, crJSON(run("build", "in_progress", ""))) },
	} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch n := calls.Add(1); {
				case n > 3*maxRefusals:
					fmt.Fprint(w, crJSON(run("build", "completed", "success")))
				case n%maxRefusals == 0:
					between(w)
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer srv.Close()
			if err := waitFast(testChecker("t", srv.URL), context.Background(), []string{"build"}, 30*time.Second); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
