package update

import (
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Starter runs this program with args outside its own service: an update
// restarts the service, which would end everything that belongs to it.
type Starter interface {
	// Start returns without waiting for the program. cancel stops it, or
	// keeps it from starting if it is only queued.
	Start(args ...string) (cancel func() error, err error)
}

// SystemdRun starts the program as a transient systemd unit.
type SystemdRun struct {
	Program   string // systemd-run
	Systemctl string // systemctl
	Exe       string // the program to start
}

// Start returns once the unit is started.
func (s SystemdRun) Start(args ...string) (func() error, error) {
	unit := fmt.Sprintf("phoniego-updater-%d.service", time.Now().UnixNano())
	err := runQuiet(s.Program, append([]string{"--unit=" + unit, "--collect", "--quiet", "--", s.Exe}, args...)...)
	if err != nil {
		return nil, err
	}
	return func() error { return runQuiet(s.Systemctl, "stop", unit) }, nil
}

// runQuiet runs a program and puts what it says into the error.
func runQuiet(program string, args ...string) error {
	if out, err := exec.Command(program, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", program, err, strings.TrimSpace(string(out)))
	}
	return nil
}
