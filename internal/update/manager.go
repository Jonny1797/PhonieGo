package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"
)

// dismissedFile in the status folder names the run whose result was
// dismissed. It is a file of its own, as only the updater writes the status.
const dismissedFile = "dismissed"

// watchInterval is how often the running program looks at the status folder,
// where an update started over SSH shows up too.
const watchInterval = 500 * time.Millisecond

// startTimeout is how long a started updater may take to record its run.
const startTimeout = 10 * time.Second

// maxOutput is how much of the updater's output the log download includes.
const maxOutput = 256 << 10

// Errors of Manager's requests.
var (
	ErrUnavailable    = errors.New("updating is unavailable here")
	ErrRunning        = errors.New("an update or rollback is running")
	ErrInvalidVersion = errors.New("not a version that can be installed")
	ErrNoPrevious     = errors.New("there is no previous version to go back to")
	ErrUploading      = errors.New("an upload is running")
)

// Progress is what the running program knows about updates of its box.
type Progress struct {
	Previous string // the version to go back to
	// Operation is the running update or going back, Result the last one
	// that ended and wasn't dismissed. Each is nil if there is none.
	Operation, Result *Status
}

// Manager is what the running program does about its software. Only an
// installed box, with Available set, changes anything.
type Manager struct {
	Installed
	StatusDir  string
	ReleaseURL string // default: DefaultBase
	Starter    Starter
	// OnChange is told the progress whenever it changed.
	OnChange func(Progress)
	// Claim, if set, is asked before an updater starts, and refuses during an
	// upload. The function it returns is called once the run is recorded.
	Claim func() (done func(), ok bool)

	starting sync.Mutex // one request starts the updater at a time
	mu       sync.Mutex // guards last and previous
	last     Progress
	// previous is the version to go back to, as last read while nothing ran:
	// a run switches the links. Nil before the first read.
	previous *string
}

// Checker looks for a release that is newer than the running version.
func (m *Manager) Checker() *Checker {
	return &Checker{Base: m.ReleaseURL, Running: m.Version, Available: m.Available}
}

// Progress reads where things stand, without telling OnChange.
func (m *Manager) Progress() Progress {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.last = m.read()
	return m.last
}

// read must be called with mu held.
func (m *Manager) read() Progress {
	if !m.Available {
		return Progress{}
	}
	var p Progress
	id := m.runID()
	s, err := ReadStatus(m.StatusDir)
	if err != nil {
		log.Printf("update status: %v", err)
		return m.last
	}
	switch {
	case s == nil || s.Operation == "":
	case s.Result == "":
		p.Operation = s
	default:
		if b, _ := os.ReadFile(filepath.Join(m.StatusDir, dismissedFile)); string(b) != id {
			p.Result = s
		}
	}
	// While a run switches the links, the one read before stays.
	if p.Operation == nil || m.previous == nil {
		v, _ := target(m.Dir, "previous")
		m.previous = &v
	}
	p.Previous = *m.previous
	return p
}

// refresh tells OnChange what changed since the last look.
func (m *Manager) refresh() {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.read()
	if reflect.DeepEqual(p, m.last) {
		return
	}
	m.last = p
	if m.OnChange != nil {
		m.OnChange(p)
	}
}

// Watch follows the status folder until ctx ends.
func (m *Manager) Watch(ctx context.Context) {
	if !m.Available {
		return
	}
	t := time.NewTicker(watchInterval)
	defer t.Stop()
	for {
		m.refresh()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Running says whether an updater runs right now, also one started over SSH.
func (m *Manager) Running() bool {
	if !m.Available {
		return false
	}
	running, err := locked(m.StatusDir)
	if err != nil {
		log.Printf("update lock: %v", err)
	}
	return running
}

// Install starts the update to version, which must be a release tag that
// isn't older than the running version. It returns once the updater has
// recorded its run.
func (m *Manager) Install(version string) error {
	if !m.Available {
		return ErrUnavailable
	}
	v, ok := parseVersion(version)
	if running, known := parseVersion(m.Version); !ok || known && compareVersions(v, running) < 0 {
		return ErrInvalidVersion
	}
	args := []string{"-version", version}
	if m.ReleaseURL != "" {
		args = append(args, "-url", m.ReleaseURL)
	}
	return m.start(OpUpdate, args...)
}

// Rollback starts going back to the previous version. It returns once the
// updater has recorded its run.
func (m *Manager) Rollback() error {
	if !m.Available {
		return ErrUnavailable
	}
	// The updater would only record a failed run.
	if _, err := target(m.Dir, "previous"); err != nil {
		return ErrNoPrevious
	}
	return m.start(OpRollback)
}

// start runs "phoniego command" outside the service.
func (m *Manager) start(command string, args ...string) error {
	m.starting.Lock()
	defer m.starting.Unlock()
	busy, err := locked(m.StatusDir)
	if err != nil {
		return err
	}
	if busy {
		return ErrRunning
	}
	if m.Claim != nil {
		done, ok := m.Claim()
		if !ok {
			return ErrUploading
		}
		defer done()
	}
	// Tells the run of this request from one that was started over SSH.
	request := strconv.FormatInt(time.Now().UnixNano(), 10)
	full := append([]string{command, "-dir", m.Dir, "-status-dir", m.StatusDir, "-request", request}, args...)
	cancel, err := m.Starter.Start(full...)
	if err != nil {
		return err
	}
	// Until the run is recorded, another request would start a second one.
	for end := time.Now().Add(startTimeout); ; time.Sleep(20 * time.Millisecond) {
		if s, _ := readStatusFile(m.StatusDir); s != nil && s.Request == request {
			break
		}
		if b, _ := os.ReadFile(filepath.Join(m.StatusDir, refusedFile)); string(b) == request {
			return ErrRunning
		}
		if time.Now().After(end) {
			// It must not start later, when an upload may be running.
			if err := cancel(); err != nil {
				return fmt.Errorf("the updater didn't start and can't be cancelled: %w", err)
			}
			return errors.New("the updater didn't start")
		}
	}
	m.refresh()
	return nil
}

// runID tells the recorded runs apart: every write of the status changes it.
func (m *Manager) runID() string {
	st, err := os.Stat(filepath.Join(m.StatusDir, StatusFile))
	if err != nil {
		return ""
	}
	return strconv.FormatInt(st.ModTime().UnixNano(), 10)
}

// Dismiss removes the result of the last run for every client. A running
// update isn't affected.
func (m *Manager) Dismiss() error {
	if !m.Available {
		return ErrUnavailable
	}
	// Before reading: a run that starts in between must not count as seen.
	id := m.runID()
	s, err := ReadStatus(m.StatusDir)
	if err != nil || s == nil || s.Result == "" {
		return err
	}
	if err := writeReplacing(filepath.Join(m.StatusDir, dismissedFile), []byte(id)); err != nil {
		return err
	}
	m.refresh()
	return nil
}

// Output is the end of what the last run printed, empty if there was none.
func (m *Manager) Output() string {
	if !m.Available {
		return ""
	}
	f, err := os.Open(filepath.Join(m.StatusDir, OutputFile))
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("update output: %v", err)
		}
		return ""
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > maxOutput {
		f.Seek(-maxOutput, io.SeekEnd)
	}
	b, _ := io.ReadAll(f)
	return strings.ToValidUTF8(string(b), "")
}
