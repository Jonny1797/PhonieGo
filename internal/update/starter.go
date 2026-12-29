package update

import (
	"fmt"
	"os/exec"
	"strings"
)

// Starter runs this program with args outside its own service: an update
// restarts the service, which would end everything that belongs to it.
type Starter interface {
	Start(args ...string) error
}

// SystemdRun starts the program as a transient systemd unit.
type SystemdRun struct {
	Program string // systemd-run
	Exe     string // the program to start
}

// Start returns once the unit is started, without waiting for it.
func (s SystemdRun) Start(args ...string) error {
	cmd := exec.Command(s.Program, append([]string{"--collect", "--quiet", "--", s.Exe}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", s.Program, err, strings.TrimSpace(string(out)))
	}
	return nil
}
