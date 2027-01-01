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

// Running is the deploy that runs now. SHA is the requested commit until the
// project folder is updated, then the commit in it; "" if none was named.
type Running struct {
	SHA   string    `json:"sha"`
	Step  string    `json:"step"`
	Since time.Time `json:"since"`
}

// Waiting is the deploy that starts after the running one. SHA "" stands for the
// newest commit of the branch.
type Waiting struct {
	SHA string `json:"sha"`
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
