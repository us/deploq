package deploy

import (
	"sync"
	"time"
)

// ProjectLocker enforces single-flight deploys per project and coalesces
// webhooks that arrive while a deploy is running down to a single "deploy the
// latest" rerun. All state is guarded by one mutex so acquire / mark-pending /
// finish are atomic with respect to each other (no lost-wakeup race).
//
// Model: at most one deploy runs per project (`running`). A webhook that can't
// acquire records its SHA in `pendingSHA` instead of being dropped; when the
// running deploy finishes it reruns ONLY if that pending SHA differs from the
// one just deployed (i.e. origin/main actually advanced) or one more deploy of
// the branch tip was requested. N piled-up webhooks therefore collapse to one
// final deploy of the newest commit (only the last one matters), while pure duplicate deliveries of the same commit do NOT
// trigger a redundant rebuild.
type ProjectLocker struct {
	mu      sync.Mutex
	locks   map[string]*projectLock
	stopped bool           // no slot is given any more
	active  sync.WaitGroup // one for each running project
}

type projectLock struct {
	running    bool    // a deploy currently owns the single-flight slot
	current    Running // what the running deploy does, for the status only
	pendingSHA string  // newest SHA requested while running ("" = none)
	pendingTip bool    // one more deploy of the branch tip was requested while running
	lastSHA    string  // last SHA deployed successfully (duplicate suppression)
}

// NewLocker creates a new ProjectLocker.
func NewLocker() *ProjectLocker {
	return &ProjectLocker{locks: make(map[string]*projectLock)}
}

// get returns (creating if needed) the lock for a project. Caller holds l.mu.
func (l *ProjectLocker) get(project string) *projectLock {
	pl, ok := l.locks[project]
	if !ok {
		pl = &projectLock{}
		l.locks[project] = pl
	}
	return pl
}

// TryAcquire attempts to start a deploy for a project.
//   - acquired:  the caller now owns the single-flight slot and MUST eventually
//     call FinishOrRerun until it returns false.
//   - duplicate: this SHA was already deployed successfully; nothing to do.
//
// If neither is true, a deploy is already running — the caller should call
// MarkPending to coalesce this request onto the in-flight deploy — or the locker
// was stopped.
func (l *ProjectLocker) TryAcquire(project, sha string) (acquired, duplicate bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	pl := l.get(project)
	// Duplicate check FIRST: a redelivery of an already-deployed SHA must be
	// recognized as a duplicate even while a *different* commit is deploying,
	// so it isn't recorded as pending and doesn't trigger a redundant rerun.
	// (The in-flight commit's own redelivery isn't in lastSHA yet, so it still
	// falls through to the running check and is coalesced + suppressed later.)
	if sha != "" && pl.lastSHA == sha {
		return false, true
	}
	if pl.running || l.stopped {
		return false, false
	}
	pl.running = true
	l.active.Add(1)
	pl.current = started(sha)
	return true, false
}

// MarkPending records the SHA of a newer deploy request that arrived while one
// is running (newest wins). An empty SHA (a release event) never replaces a
// queued one. Returns false if no deploy is actually running (a slot freed in the
// race window between a failed TryAcquire and this call) so the caller can retry,
// and after Stop.
func (l *ProjectLocker) MarkPending(project, sha string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	pl := l.get(project)
	if !pl.running || l.stopped {
		return false
	}
	if sha != "" {
		pl.pendingSHA = sha
	}
	return true
}

// MarkPendingTip is MarkPending for a request that has no SHA and that no push
// stands for: it asks for one more deploy of the branch tip.
func (l *ProjectLocker) MarkPendingTip(project string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	pl := l.get(project)
	if !pl.running || l.stopped {
		return false
	}
	pl.pendingTip = true
	return true
}

// FinishOrRerun records a deploy's outcome and reports whether to immediately
// redeploy. It reruns when a pending SHA was recorded that differs from the one
// just deployed (i.e. origin/main actually advanced), or when a deploy of the
// branch tip was requested (MarkPendingTip), which has no SHA to compare. A
// duplicate delivery of the same commit clears pending without a redundant
// rebuild. On rerun it keeps the slot owned by the caller and returns the SHA to
// deploy next ("" = the branch tip); otherwise it releases the slot. lastSHA is
// recorded only on success, so a failed deploy can be retried with the same SHA.
func (l *ProjectLocker) FinishOrRerun(project, deployedSHA string, success bool) (nextSHA string, rerun bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	pl := l.get(project)
	if success && deployedSHA != "" {
		pl.lastSHA = deployedSHA
	}
	pending, tip := pl.pendingSHA, pl.pendingTip
	pl.pendingSHA, pl.pendingTip = "", false
	if pending == deployedSHA {
		pending = ""
	}
	if pending != "" || tip {
		pl.current = started(pending)
		return pending, true // keep running == true; caller loops on `pending`
	}
	pl.running = false
	l.active.Done()
	return "", false
}

func started(sha string) Running {
	return Running{Commit: sha, Phase: "starting", Since: time.Now()}
}

// SetPhase records what the running deploy does now.
func (l *ProjectLocker) SetPhase(project, phase string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.get(project).current.Phase = phase
}

// SetCommit records the commit that the running deploy has found in the project folder.
func (l *ProjectLocker) SetCommit(project, sha string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.get(project).current.Commit = sha
}

// Activity returns the running and the waiting deploy of a project, nil if there
// is none.
func (l *ProjectLocker) Activity(project string) (*Running, *Waiting) {
	l.mu.Lock()
	defer l.mu.Unlock()
	pl, ok := l.locks[project]
	if !ok || !pl.running {
		return nil, nil
	}
	running := pl.current
	return &running, pl.waiting()
}

// waiting returns the deploy that starts after the running one, nil if there is
// none. The running commit sent again does not wait: it brings no new deploy
// unless the running one fails before it has updated the folder. Caller holds l.mu.
func (pl *projectLock) waiting() *Waiting {
	pending := pl.pendingSHA
	if pending == pl.current.Commit {
		pending = ""
	}
	if pending == "" && !pl.pendingTip {
		return nil
	}
	return &Waiting{Commit: pending}
}

// Stop lets the running deploys finish but gives no slot for another one. It
// returns the waiting deploys, by project, which now never start.
func (l *ProjectLocker) Stop() map[string]Waiting {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.stopped = true
	dropped := make(map[string]Waiting)
	for project, pl := range l.locks {
		if w := pl.waiting(); w != nil {
			dropped[project] = *w
		}
		pl.pendingSHA, pl.pendingTip = "", false
	}
	return dropped
}

// Stopped reports whether Stop was called.
func (l *ProjectLocker) Stopped() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.stopped
}

// LastSHA returns the last successfully deployed SHA for a project.
func (l *ProjectLocker) LastSHA(project string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	pl, ok := l.locks[project]
	if !ok {
		return ""
	}
	return pl.lastSHA
}
