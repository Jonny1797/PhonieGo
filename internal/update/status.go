package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// The updater leaves in the status folder what it is doing. The folder is in
// memory (/run), so it survives a restart of PhonieGo, not a power cut.
const (
	DefaultStatusDir = "/run/phoniego-update"
	StatusFile       = "status.json" // the last run, replaced in one step
	OutputFile       = "output.log"  // everything the last run printed
	lockFile         = "lock"        // locked while the updater runs
	refusedFile      = "refused"     // the last request that found the lock taken
)

// Status.Operation
const (
	OpUpdate   = "update"
	OpRollback = "rollback"
)

// Status.Phase
const (
	PhaseDownloading = "downloading"
	PhaseInstalling  = "installing"
	PhaseRestarting  = "restarting"
	PhaseGoingBack   = "going_back"
)

// Status.Result
const (
	ResultUpdated        = "updated"
	ResultAlreadyRunning = "already_running" // nothing to install
	ResultRolledBack     = "rolled_back"     // went back by hand
	ResultNoConnection   = "no_connection"
	ResultDamaged        = "damaged_download"
	ResultStartFailed    = "start_failed" // the new one didn't start, the old one runs again
	ResultFailed         = "failed"       // anything else
)

// Status describes the run of the updater that is going on, or else the last
// one.
type Status struct {
	Operation string `json:"operation"`
	From      string `json:"from,omitempty"` // the version that ran before
	To        string `json:"to,omitempty"`   // the version to switch to, once known
	Phase     string `json:"phase,omitempty"`
	Result    string `json:"result,omitempty"` // empty while running
	Request   string `json:"request,omitempty"`
	Running   bool   `json:"-"` // the updater holds the lock
}

// ReadStatus returns what is recorded in dir, nil if nothing is. A run without
// a result whose updater is gone, because it was killed, counts as failed.
func ReadStatus(dir string) (*Status, error) {
	running, err := locked(dir)
	if err != nil {
		return nil, err
	}
	s, err := readStatusFile(dir)
	if err != nil {
		return nil, err
	}
	if !running && s != nil && s.Result == "" {
		// It may have finished just now, and the result is written before the
		// lock is given up.
		if s, err = readStatusFile(dir); err != nil || s == nil {
			return nil, err
		}
		if s.Result == "" {
			s.Result = ResultFailed
		}
	}
	if running {
		if s == nil {
			s = &Status{}
		}
		s.Running = true
	}
	return s, nil
}

func readStatusFile(dir string) (*Status, error) {
	b, err := os.ReadFile(filepath.Join(dir, StatusFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s := &Status{}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, fmt.Errorf("%s: %w", StatusFile, err)
	}
	return s, nil
}

// The lock is a POSIX record lock: the system drops it however the process
// ends, programs it started don't inherit it, and it can be asked about without
// taking it, so that reading never gets in the way of an updater that starts.
func wholeFile() syscall.Flock_t {
	return syscall.Flock_t{Type: syscall.F_WRLCK, Whence: io.SeekStart}
}

func locked(dir string) (bool, error) {
	f, err := os.Open(filepath.Join(dir, lockFile))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	l := wholeFile()
	if err := syscall.FcntlFlock(f.Fd(), syscall.F_GETLK, &l); err != nil {
		return false, err
	}
	return l.Type != syscall.F_UNLCK, nil
}

var errBusy = errors.New("another update or rollback is already running, try again when it has finished")

// lock takes the lock of dir until the returned file is closed.
func lock(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, lockFile), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	l := wholeFile()
	err = syscall.FcntlFlock(f.Fd(), syscall.F_SETLK, &l)
	if errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.EACCES) {
		err = errBusy
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// writeReplacing replaces the file at path in one step, so that a reader never
// sees half of it.
func writeReplacing(path string, b []byte) error {
	if err := os.WriteFile(path+".new", b, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// record writes the status file. It is for watching only: that it can't be
// written never stops an update.
func (c *Config) record() {
	b, err := json.Marshal(c.status)
	if err == nil {
		err = writeReplacing(filepath.Join(c.StatusDir, StatusFile), b)
	}
	if err != nil {
		c.say("Can't write the status: %v", err)
	}
}

func (c *Config) phase(p string) {
	c.status.Phase = p
	c.record()
}

// resultError is an error that knows which Status.Result it means.
type resultError struct {
	result string
	error
}

func (e resultError) Unwrap() error { return e.error }

// run does op while holding the lock, and records its progress, output and
// result.
func (c *Config) run(op string, do func() error) error {
	c.defaults()
	l, err := lock(c.StatusDir)
	if err != nil {
		// The request that started this run waits for its record.
		if errors.Is(err, errBusy) && c.Request != "" {
			if e := writeReplacing(filepath.Join(c.StatusDir, refusedFile), []byte(c.Request)); e != nil {
				c.say("Can't write the status: %v", e)
			}
		}
		return err
	}
	defer l.Close()
	c.status = Status{Operation: op, Request: c.Request}
	c.status.From, _ = target(c.Dir, "current")
	if op == OpRollback {
		c.status.To, _ = target(c.Dir, "previous")
	} else {
		c.status.To = c.Version
	}
	c.record()

	out, err := os.Create(filepath.Join(c.StatusDir, OutputFile))
	if err != nil {
		return err
	}
	defer out.Close()
	// The file first: it gets the line even if the terminal has gone.
	c.Out = io.MultiWriter(out, c.Out)

	err = do()
	c.restoreReadOnly(bootDir, "/")
	var re resultError
	switch {
	case errors.As(err, &re):
		c.status.Result = re.result
	case err != nil:
		c.status.Result = ResultFailed
	}
	if err != nil {
		// The caller prints it to the terminal.
		fmt.Fprintf(out, "phoniego %s: %v\n", op, err)
	}
	c.status.Phase = ""
	c.record()
	return err
}
