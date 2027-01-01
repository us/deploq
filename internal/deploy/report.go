package deploy

import "time"

// Report is the answer of /status/{project}: the last finished deploy and, while
// there is one, the deploy that runs now and the one that waits for it.
type Report struct {
	Status string `json:"status,omitempty"` // only before the first finished deploy
	*Result
	Running *Running `json:"running,omitempty"`
	Waiting *Waiting `json:"waiting,omitempty"`
}

// Running is the deploy that runs now. Commit is the requested one until the
// project folder is updated, then the one in it; "" if none was named.
//
// The names are not sha and step: scripts search the answer for those with grep,
// and would take a running deploy for a finished one.
type Running struct {
	Commit string    `json:"commit"`
	Phase  string    `json:"phase"`
	Since  time.Time `json:"since"`
}

// Waiting is the deploy that starts after the running one. Commit "" stands for
// the newest commit of the branch.
type Waiting struct {
	Commit string `json:"commit"`
}

// Report returns the state of a project.
func (d *Deployer) Report(projectName string) Report {
	// The running deploy is read first. The other way round, a deploy that ends in
	// between would be missing in both.
	running, waiting := d.locker.Activity(projectName)
	r := Report{Result: d.Status(projectName), Running: running, Waiting: waiting}
	if r.Result == nil {
		r.Status = "no deploys yet"
	}
	return r
}
