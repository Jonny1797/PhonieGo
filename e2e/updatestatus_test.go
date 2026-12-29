package e2e

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Jonny1797/PhonieGo/internal/update"
)

// gatedRelease serves the release r, but holds back the program until open is
// called, so that the updater stays in its download.
func gatedRelease(t *testing.T, r *releaseFiles) (url string, open func()) {
	t.Helper()
	gate := make(chan struct{})
	files := http.FileServer(http.Dir(r.dir))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/phoniego-") {
			select {
			case <-gate:
			case <-req.Context().Done():
				return
			}
		}
		files.ServeHTTP(w, req)
	}))
	var once sync.Once
	open = func() { once.Do(func() { close(gate) }) }
	t.Cleanup(func() { open(); srv.Close() })
	return srv.URL, open
}

// updater is a running "phoniego update" or "phoniego rollback".
type updater struct {
	cmd  *exec.Cmd
	out  bytes.Buffer
	done chan error
}

func (b *updateBox) start(args ...string) *updater {
	b.t.Helper()
	u := &updater{cmd: b.command(args...), done: make(chan error, 1)}
	u.cmd.Stdout, u.cmd.Stderr = &u.out, &u.out
	// A program that outlives a killed updater must not keep Wait waiting.
	u.cmd.WaitDelay = time.Second
	if err := u.cmd.Start(); err != nil {
		b.t.Fatal(err)
	}
	go func() { u.done <- u.cmd.Wait() }()
	b.t.Cleanup(func() { u.cmd.Process.Kill() })
	return u
}

func (u *updater) wait(t *testing.T) (string, error) {
	t.Helper()
	select {
	case err := <-u.done:
		return u.out.String(), err
	case <-time.After(30 * time.Second):
		t.Fatal("the updater doesn't end")
		return "", nil
	}
}

// recorded is what the status folder says about the last run.
func (b *updateBox) recorded() update.Status {
	b.t.Helper()
	s, err := update.ReadStatus(b.status)
	if err != nil {
		b.t.Fatal(err)
	}
	if s == nil {
		return update.Status{}
	}
	return *s
}

func (b *updateBox) waitRecorded(want update.Status) {
	b.t.Helper()
	var got update.Status
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if got = b.recorded(); got == want {
			return
		}
	}
	b.t.Fatalf("status = %+v, want %+v", got, want)
}

func (b *updateBox) output() string {
	data, _ := os.ReadFile(filepath.Join(b.status, update.OutputFile))
	return string(data)
}

func TestASecondUpdateOrRollbackDuringARunningOneChangesNothing(t *testing.T) {
	b := installedBox(t)
	url, open := gatedRelease(t, newRelease(t, "v2", nil))
	first := b.start("update", "-url", url)
	running := update.Status{Operation: "update", From: "v1", To: "v2", Phase: "downloading", Running: true}
	b.waitRecorded(running)
	output := b.output()

	other := newRelease(t, "v3", nil)
	for _, args := range [][]string{{"update", "-url", other.srv.URL}, {"rollback"}} {
		out, err := b.run(args...)
		if err == nil || !strings.Contains(out, "already running") {
			t.Fatalf("second %s: err=%v out=%s", args[0], err, out)
		}
	}
	if got := b.recorded(); got != running {
		t.Errorf("status = %+v, want it unchanged", got)
	}
	if got := b.output(); got != output {
		t.Errorf("output of the first run changed: %q", got)
	}
	if b.link("current") != "releases/v1" || b.log("restarts") != "releases/v1\n" {
		t.Errorf("the second one changed the box: current=%q restarts=%q", b.link("current"), b.log("restarts"))
	}

	open()
	if out, err := first.wait(t); err != nil {
		t.Fatalf("the first update failed: %v\n%s", err, out)
	}
	if b.link("current") != "releases/v2" {
		t.Errorf("current = %q", b.link("current"))
	}
}

// hold makes script wait before it does anything, for as long as the file named
// by the version of "current" exists: <dir>/hold-<version>.
func (b *updateBox) hold(script string) {
	b.t.Helper()
	real, err := os.ReadFile(script)
	if err != nil {
		b.t.Fatal(err)
	}
	writeFile(b.t, script+".real", string(real), 0o755)
	dir := filepath.Dir(b.root)
	writeFile(b.t, script, "#!/bin/sh\nwhile [ $1 != is-active ] && [ -e "+dir+"/hold-$(basename $(readlink "+b.root+"/current)) ]; do sleep 0.05; done\n"+
		"exec "+script+".real \"$@\"\n", 0o755)
	b.t.Cleanup(func() { b.release("v1"); b.release("v2") })
}

func (b *updateBox) block(version string) {
	writeFile(b.t, filepath.Join(filepath.Dir(b.root), "hold-"+version), "", 0o644)
}

func (b *updateBox) release(version string) {
	os.Remove(filepath.Join(filepath.Dir(b.root), "hold-"+version))
}

func TestTheStatusShowsOperationVersionsAndPhaseOfARun(t *testing.T) {
	b := installedBox(t)
	b.hold(b.apt)
	b.hold(b.systemd)
	b.block("v1") // apt, then the restart after going back
	b.block("v2") // the restart of the new version
	url, open := gatedRelease(t, newRelease(t, "v2", brokenProgram()))
	u := b.start("update", "-url", url, "-os-updates")
	want := update.Status{Operation: "update", From: "v1", To: "v2", Phase: "downloading", Running: true}
	b.waitRecorded(want)
	first, err := os.Open(filepath.Join(b.status, update.StatusFile))
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	before, _ := os.ReadFile(first.Name())

	open()
	want.Phase = "installing"
	b.waitRecorded(want)
	b.release("v1")
	want.Phase = "restarting"
	b.waitRecorded(want)
	b.block("v1")
	b.release("v2")
	want.Phase = "going_back"
	b.waitRecorded(want)
	b.release("v1")

	out, err := u.wait(t)
	if err == nil {
		t.Fatalf("a broken version was accepted:\n%s", out)
	}
	b.waitRecorded(update.Status{Operation: "update", From: "v1", To: "v2", Result: "start_failed"})
	// Replaced, never rewritten: a reader that has the file open keeps all of
	// what it opened.
	if after, _ := io.ReadAll(first); !bytes.Equal(after, before) {
		t.Errorf("the status file was changed in place: %s, then %s", before, after)
	}
	// Everything it printed, the error too.
	if got := b.output(); got != out {
		t.Errorf("recorded output:\n%s\nprinted:\n%s", got, out)
	}
}

func TestUpdatedIsRecordedOnlyOnceTheNewVersionHasKeptRunning(t *testing.T) {
	b := installedBox(t)
	r := newRelease(t, "v2", nil)
	u := b.start("update", "-url", r.srv.URL, "-stable", "4s")
	want := update.Status{Operation: "update", From: "v1", To: "v2", Phase: "restarting", Running: true}
	b.waitRecorded(want)
	for i := 0; i < 100 && b.log("restarts") != "releases/v1\nreleases/v2\n"; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	b.waitUp()
	// The new version answers, but hasn't kept running long enough yet.
	time.Sleep(time.Second)
	if got := b.recorded(); got != want {
		t.Errorf("status during the check = %+v", got)
	}
	out, err := u.wait(t)
	if err != nil {
		t.Fatal(err, out)
	}
	b.waitRecorded(update.Status{Operation: "update", From: "v1", To: "v2", Result: "updated"})
	if got := b.output(); got != out {
		t.Errorf("recorded output:\n%s\nprinted:\n%s", got, out)
	}
}

func TestTheStatusRecordsHowARunEnded(t *testing.T) {
	b := installedBox(t)
	check := func(args []string, want update.Status) {
		t.Helper()
		out, _ := b.run(args...)
		if got := b.recorded(); got != want {
			t.Errorf("%v: status = %+v, want %+v\n%s", args, got, want, out)
		}
		if got := b.output(); got != out {
			t.Errorf("%v: recorded output:\n%s\nprinted:\n%s", args, got, out)
		}
	}
	v2 := newRelease(t, "v2", nil)
	damaged := newRelease(t, "v3", nil)
	writeFile(t, filepath.Join(damaged.dir, "phoniego-v3_linux_arm64"), "damaged", 0o755)
	cut := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/phoniego-") {
			w.Header().Set("Content-Length", "1000")
			w.Write([]byte("half")) // the connection then ends early
			return
		}
		http.FileServer(http.Dir(damaged.dir)).ServeHTTP(w, req)
	}))
	defer cut.Close()

	check([]string{"rollback"}, update.Status{Operation: "rollback", From: "v1", Result: "failed"})
	check([]string{"update", "-url", "http://127.0.0.1:1"}, update.Status{Operation: "update", From: "v1", Result: "no_connection"})
	check([]string{"update", "-url", "http://127.0.0.1:1", "-version", "v9"}, update.Status{Operation: "update", From: "v1", To: "v9", Result: "no_connection"})
	check([]string{"update", "-url", v2.srv.URL + "/nothing"}, update.Status{Operation: "update", From: "v1", Result: "failed"})
	check([]string{"update", "-url", damaged.srv.URL}, update.Status{Operation: "update", From: "v1", To: "v3", Result: "damaged_download"})
	check([]string{"update", "-url", cut.URL}, update.Status{Operation: "update", From: "v1", To: "v3", Result: "damaged_download"})
	check([]string{"update", "-url", v2.srv.URL}, update.Status{Operation: "update", From: "v1", To: "v2", Result: "updated"})
	check([]string{"update", "-url", v2.srv.URL}, update.Status{Operation: "update", From: "v2", To: "v2", Result: "already_running"})
	check([]string{"rollback"}, update.Status{Operation: "rollback", From: "v2", To: "v1", Result: "rolled_back"})
	writeFile(t, filepath.Join(b.root, "releases/v2/phoniego"), string(brokenProgram()), 0o755)
	check([]string{"rollback"}, update.Status{Operation: "rollback", From: "v1", To: "v2", Result: "start_failed"})
}

func TestAKilledUpdaterCountsAsFailedAndLeavesTheLockFree(t *testing.T) {
	b := installedBox(t)
	// Killed while a program it started is still running.
	b.hold(b.apt)
	b.block("v1")
	r := newRelease(t, "v2", nil)
	u := b.start("update", "-url", r.srv.URL, "-os-updates")
	b.waitRecorded(update.Status{Operation: "update", From: "v1", To: "v2", Phase: "installing", Running: true})
	if err := u.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	u.wait(t)
	b.waitRecorded(update.Status{Operation: "update", From: "v1", To: "v2", Phase: "installing", Result: "failed"})

	if out, err := b.run("update", "-url", r.srv.URL); err != nil {
		t.Fatalf("no update after a killed one: %v\n%s", err, out)
	}
}

func TestTheNextRunMakesTheSystemReadOnlyAgainAfterAKilledUpdater(t *testing.T) {
	b := installedBox(t)
	writeFile(t, b.proc, "/dev/mmcblk0p2 / ext4 ro,relatime 0 0\n", 0o644)
	b.hold(b.apt)
	b.block("v1")
	r := newRelease(t, "v2", nil)
	u := b.start("update", "-url", r.srv.URL, "-os-updates")
	b.waitRecorded(update.Status{Operation: "update", From: "v1", To: "v2", Phase: "installing", Running: true})
	if err := u.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	u.wait(t)
	writeFile(t, b.proc, "/dev/mmcblk0p2 / ext4 rw,relatime 0 0\n", 0o644)

	// Even a run that has nothing to do.
	b.run("rollback")
	want := "-o remount,rw /\n-o remount,ro /\n"
	if got := b.log("mount.log"); got != want {
		t.Errorf("mount calls = %q, want %q", got, want)
	}
	// Once: a system that someone else made writable stays so.
	b.run("rollback")
	if got := b.log("mount.log"); got != want {
		t.Errorf("mount calls after another run = %q", got)
	}
}

func TestTheNextRunAlsoPutsTheBootPartitionBackAfterAKilledUpdater(t *testing.T) {
	b := installedBox(t)
	writeFile(t, b.proc, readOnlyMounts, 0o644)
	b.hold(b.apt)
	b.block("v1")
	r := newRelease(t, "v2", nil)
	u := b.start("update", "-url", r.srv.URL, "-os-updates")
	const writable = "-o remount,rw /\n-o remount,rw /boot/firmware\n"
	for end := time.Now().Add(10 * time.Second); b.log("mount.log") != writable; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("mount calls = %q", b.log("mount.log"))
		}
	}
	if err := u.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	u.wait(t)
	writeFile(t, b.proc, strings.ReplaceAll(readOnlyMounts, " ro,", " rw,"), 0o644)

	b.run("rollback") // even a run that has nothing to do
	if got, want := b.log("mount.log"), writable+"-o remount,ro /boot/firmware\n-o remount,ro /\n"; got != want {
		t.Errorf("mount calls = %q, want %q", got, want)
	}
}
