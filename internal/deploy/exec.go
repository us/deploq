package deploy

import (
	"os"
	"os/exec"
	"syscall"
	"time"
)

var (
	// termGrace is how long a command may clean up after it was asked to end.
	// Stopping containers often takes 20 to 30 seconds.
	termGrace = 30 * time.Second
	// killGrace is how long a process that the command left behind may hold its
	// output pipe before runGroup returns without it.
	killGrace = 10 * time.Second
)

// runGroup is cmd.Run for a command in a process group of its own. When its
// context ends, the WHOLE group gets SIGTERM, and SIGKILL if a part of it still
// runs after termGrace. It then returns only when the group has ended or was killed.
//
// The group is also a session of its own, without a terminal. Otherwise git or ssh,
// started by "deploq deploy", would ask there for a password or a host key and hang,
// because only the foreground group can read the answer. Now they fail and say why.
//
// Without the group, cancelling `sh -c "./rolling-deploy.sh"` ends only the `sh`;
// the script and the `docker build` / `docker compose` it spawned are reparented
// to init and keep running detached. deploq then thinks the deploy failed,
// releases the lock, and the next webhook starts a SECOND build that races the
// orphan: two concurrent compiles fighting for CPU (the load-15 incident).
func runGroup(cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.WaitDelay = killGrace
	var gone chan struct{}
	cmd.Cancel = func() error {
		// WaitDelay counts from now on and then closes the output pipe. A cleanup
		// that still prints would die of that.
		cmd.WaitDelay = termGrace + killGrace
		group := -cmd.Process.Pid
		if err := syscall.Kill(group, syscall.SIGTERM); err == syscall.ESRCH {
			return os.ErrProcessDone // it ended by itself just now, which is no error
		} else if err != nil {
			return err
		}
		gone = make(chan struct{})
		go func() {
			defer close(gone)
			for end := time.Now().Add(termGrace); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
				if syscall.Kill(group, 0) == syscall.ESRCH {
					return
				}
			}
			_ = syscall.Kill(group, syscall.SIGKILL)
		}()
		return nil
	}
	err := cmd.Run()
	if gone != nil {
		<-gone
	}
	return err
}
