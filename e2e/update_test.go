package e2e

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// updateBox is an installed box in a temporary folder. Its systemd is a small
// script that starts the program of "current" in the background.
type updateBox struct {
	t       *testing.T
	root    string // program folder
	data    string
	port    int
	systemd string
	proc    string // fake /proc/mounts
	apt     string
	mount   string
	status  string // folder of the updater's status file, lock and output
}

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

// fakeMPD is a stand-in for the MPD of a release that starts the real one.
func fakeMPD(t *testing.T) string {
	real, err := exec.LookPath("mpd")
	if err != nil {
		t.Fatal(err)
	}
	return "#!/bin/sh\nexec " + real + " \"$@\"\n"
}

func installedBox(t *testing.T) *updateBox {
	t.Helper()
	dir := t.TempDir()
	b := &updateBox{t: t, root: filepath.Join(dir, "opt"), data: filepath.Join(dir, "data"), port: freePort(t),
		systemd: filepath.Join(dir, "systemctl"), proc: filepath.Join(dir, "mounts"), apt: filepath.Join(dir, "apt-get"), mount: filepath.Join(dir, "mount"),
		status: filepath.Join(dir, "run")}
	exe, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(b.root, "releases/v1/phoniego"), string(exe), 0o755)
	writeFile(t, filepath.Join(b.root, "releases/v1/mpd"), fakeMPD(t), 0o755)
	if err := os.Symlink("releases/v1", filepath.Join(b.root, "current")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(b.data, "cards.json"), `{"version":1,"cards":{"04AA":{"name":"Mine","commands":["shutdown"]}}}`+"\n", 0o644)
	writeFile(t, filepath.Join(b.data, "positions.json"), `{"version":1}`+"\n", 0o644)
	writeFile(t, filepath.Join(b.data, "settings.json"), `{"version":1,"startup_volume":20,"max_volume":55,"startup_sound":false}`+"\n", 0o644)
	writeFile(t, b.proc, "/dev/mmcblk0p2 / ext4 rw,relatime 0 0\n", 0o644)
	writeFile(t, b.systemd, `#!/bin/bash
# Fakes systemctl: "restart" starts the program of "current", "is-active" asks whether it runs.
pid=`+dir+`/pid
# A process that ended but isn't collected yet doesn't run.
alive() { s=$(ps -o stat= -p "$(cat $pid 2>/dev/null)" 2>/dev/null) && [ "${s:0:1}" != Z ]; }
case $1 in
restart)
  if alive; then
    # Like systemd, which ends everything that belongs to the service.
    kill -- -$(cat $pid)
    while alive; do sleep 0.05; done
  fi
  readlink `+b.root+`/current >>`+dir+`/restarts
  setsid `+b.root+`/current/phoniego -data `+b.data+` -listen 127.0.0.1:`+fmt.Sprint(b.port)+` -mpd `+b.root+`/current/mpd $(cat `+dir+`/flags 2>/dev/null) >/dev/null 2>&1 </dev/null &
  echo $! >$pid
  ;;
is-active) alive ;;
esac
`, 0o755)
	writeFile(t, b.apt, "#!/bin/sh\necho \"$@\" >>"+dir+"/apt.log\n", 0o755)
	writeFile(t, b.mount, "#!/bin/sh\necho \"$@\" >>"+dir+"/mount.log\n", 0o755)
	t.Cleanup(func() {
		if pid, err := os.ReadFile(filepath.Join(dir, "pid")); err == nil {
			exec.Command("kill", "--", "-"+strings.TrimSpace(string(pid))).Run()
		}
	})
	if out, err := exec.Command(b.systemd, "restart", "phoniego").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	b.waitUp()
	return b
}

func (b *updateBox) waitUp() {
	b.t.Helper()
	for i := 0; i < 100; i++ {
		if resp, err := http.Get(b.url()); err == nil {
			resp.Body.Close()
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	b.t.Fatal("the box doesn't answer")
}

func (b *updateBox) url() string { return fmt.Sprintf("http://127.0.0.1:%d/", b.port) }

func (b *updateBox) running() bool {
	resp, err := http.Get(b.url())
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == 200
}

func (b *updateBox) log(name string) string {
	data, _ := os.ReadFile(filepath.Join(filepath.Dir(b.root), name))
	return string(data)
}

func (b *updateBox) link(name string) string {
	t, err := os.Readlink(filepath.Join(b.root, name))
	if err != nil {
		return ""
	}
	return t
}

// run runs "phoniego update" or "phoniego rollback" and returns its output.
func (b *updateBox) run(args ...string) (string, error) {
	b.t.Helper()
	out, err := b.command(args...).CombinedOutput()
	return string(out), err
}

// command is "phoniego update" or "phoniego rollback" for this box. A flag in
// args wins over the same one given here.
func (b *updateBox) command(args ...string) *exec.Cmd {
	full := []string{args[0], "-dir", b.root, "-status-dir", b.status, "-systemctl", b.systemd, "-health-url", b.url(),
		"-health-wait", "10s", "-stable", "1s", "-apt", b.apt, "-mount", b.mount, "-proc-mounts", b.proc}
	return exec.Command(binary, append(full, args[1:]...)...)
}

func (b *updateBox) dataSnapshot() string {
	var sb strings.Builder
	for _, n := range []string{"cards.json", "positions.json", "settings.json"} {
		d, _ := os.ReadFile(filepath.Join(b.data, n))
		sb.WriteString(n + ":" + string(d))
	}
	return sb.String()
}

// releaseFiles is a folder of release files that a test server hands out.
type releaseFiles struct {
	dir string
	srv *httptest.Server
}

// newRelease makes the files of version v. phoniego is what the new
// program is: nil means the real one.
func newRelease(t *testing.T, version string, phoniego []byte) *releaseFiles {
	t.Helper()
	dir := t.TempDir()
	if phoniego == nil {
		var err error
		if phoniego, err = os.ReadFile(binary); err != nil {
			t.Fatal(err)
		}
	}
	pname := "phoniego-" + version + "_linux_arm64"
	writeFile(t, filepath.Join(dir, pname), string(phoniego), 0o755)
	stage := t.TempDir()
	writeFile(t, filepath.Join(stage, "mpd"), fakeMPD(t), 0o755)
	writeFile(t, filepath.Join(stage, "runtime-packages.txt"), "libfoo\n", 0o644)
	mname := "mpd-0.24-abc123_linux_arm64.tar.xz"
	if out, err := exec.Command("tar", "cJf", filepath.Join(dir, mname), "-C", stage, "mpd", "runtime-packages.txt").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	var sums bytes.Buffer
	for _, n := range []string{pname, mname} {
		d, _ := os.ReadFile(filepath.Join(dir, n))
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(d), n)
	}
	writeFile(t, filepath.Join(dir, "SHA256SUMS"), sums.String(), 0o644)
	r := &releaseFiles{dir: dir}
	r.srv = httptest.NewServer(http.FileServer(http.Dir(dir)))
	t.Cleanup(r.srv.Close)
	return r
}

func brokenProgram() []byte { return []byte("#!/bin/sh\necho 'I do not start' >&2\nexit 1\n") }

func TestOneCommandUpdatesToTheLatestRelease(t *testing.T) {
	b := installedBox(t)
	before := b.dataSnapshot()
	r := newRelease(t, "v2", nil)

	out, err := b.run("update", "-url", r.srv.URL)
	if err != nil {
		t.Fatalf("update failed: %v\n%s", err, out)
	}
	if got := b.link("current"); got != "releases/v2" {
		t.Errorf("current = %q, want releases/v2", got)
	}
	if got := b.link("previous"); got != "releases/v1" {
		t.Errorf("previous = %q, want releases/v1", got)
	}
	if got := b.log("restarts"); got != "releases/v1\nreleases/v2\n" {
		t.Errorf("service started with %q", got)
	}
	if !b.running() {
		t.Error("the box doesn't run after the update")
	}
	if b.dataSnapshot() != before {
		t.Error("the update changed cards, positions or settings")
	}
	if _, err := os.Stat(filepath.Join(b.root, "releases/v2/mpd")); err != nil {
		t.Errorf("MPD of the release isn't installed: %v", err)
	}
	if entries, _ := os.ReadDir(b.root); len(entries) != 3 { // releases, current, previous
		t.Errorf("leftovers in the program folder: %v", entries)
	}
}

func TestUpdatingAgainWhenAlreadyCurrentChangesNothing(t *testing.T) {
	b := installedBox(t)
	r := newRelease(t, "v2", nil)
	if out, err := b.run("update", "-url", r.srv.URL); err != nil {
		t.Fatal(err, out)
	}
	out, err := b.run("update", "-url", r.srv.URL)
	if err != nil || !strings.Contains(out, "Already running v2") {
		t.Fatalf("err=%v out=%s", err, out)
	}
	if got := b.log("restarts"); got != "releases/v1\nreleases/v2\n" {
		t.Errorf("service was restarted again: %q", got)
	}
	if b.link("previous") != "releases/v1" {
		t.Error("previous changed")
	}
}

func TestReleaseWithAWrongChecksumIsRefusedAndNothingChanges(t *testing.T) {
	for _, victim := range []string{"phoniego-v2_linux_arm64", "mpd-0.24-abc123_linux_arm64.tar.xz"} {
		t.Run(victim, func(t *testing.T) {
			b := installedBox(t)
			before := b.dataSnapshot()
			r := newRelease(t, "v2", nil)
			f, err := os.OpenFile(filepath.Join(r.dir, victim), os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			b1 := make([]byte, 1)
			f.ReadAt(b1, 10)
			f.WriteAt([]byte{b1[0] ^ 0xff}, 10)
			f.Close()

			out, err := b.run("update", "-url", r.srv.URL)
			if err == nil || !strings.Contains(out, "checksum") {
				t.Fatalf("want a checksum error, got err=%v out=%s", err, out)
			}
			assertUntouched(t, b, before)
		})
	}
}

func TestIncompleteDownloadIsRefusedAndNothingChanges(t *testing.T) {
	b := installedBox(t)
	before := b.dataSnapshot()
	r := newRelease(t, "v2", nil)
	full, _ := os.ReadFile(filepath.Join(r.dir, "phoniego-v2_linux_arm64"))
	mux := http.NewServeMux()
	mux.HandleFunc("/phoniego-v2_linux_arm64", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(len(full)))
		w.Write(full[:len(full)/2]) // the connection then ends early
	})
	mux.Handle("/", http.FileServer(http.Dir(r.dir)))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	if out, err := b.run("update", "-url", srv.URL); err == nil {
		t.Fatalf("an incomplete download was accepted:\n%s", out)
	}
	assertUntouched(t, b, before)
}

func TestUnreachableReleaseChangesNothing(t *testing.T) {
	b := installedBox(t)
	before := b.dataSnapshot()
	if out, err := b.run("update", "-url", "http://127.0.0.1:1"); err == nil {
		t.Fatalf("update without a release succeeded:\n%s", out)
	}
	assertUntouched(t, b, before)
}

func assertUntouched(t *testing.T, b *updateBox, dataBefore string) {
	t.Helper()
	if b.link("current") != "releases/v1" || b.link("previous") != "" {
		t.Errorf("links changed: current=%q previous=%q", b.link("current"), b.link("previous"))
	}
	if got := b.log("restarts"); got != "releases/v1\n" {
		t.Errorf("the service was restarted: %q", got)
	}
	if !b.running() {
		t.Error("the box doesn't run")
	}
	if b.dataSnapshot() != dataBefore {
		t.Error("data changed")
	}
	entries, _ := os.ReadDir(b.root)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if strings.Join(names, ",") != "current,releases" {
		t.Errorf("leftovers in the program folder: %v", names)
	}
	if rel, _ := os.ReadDir(filepath.Join(b.root, "releases")); len(rel) != 1 {
		t.Errorf("leftovers in releases: %v", rel)
	}
}

func TestVersionThatDoesNotStartIsReplacedByThePreviousOneByItself(t *testing.T) {
	b := installedBox(t)
	before := b.dataSnapshot()
	r := newRelease(t, "v2", brokenProgram())

	out, err := b.run("update", "-url", r.srv.URL)
	if err == nil {
		t.Fatalf("a broken version was accepted:\n%s", out)
	}
	if !strings.Contains(out, "Going back") {
		t.Errorf("the output doesn't say that it goes back:\n%s", out)
	}
	if got := b.log("restarts"); got != "releases/v1\nreleases/v2\nreleases/v1\n" {
		t.Errorf("service started with %q", got)
	}
	b.waitUp()
	assertAfterReturn(t, b, before)
}

func TestVersionThatStartsButCrashesLaterIsReplacedToo(t *testing.T) {
	b := installedBox(t)
	before := b.dataSnapshot()
	// Answers for a moment, then ends.
	r := newRelease(t, "v2", []byte("#!/bin/sh\nexec python3 -I -c \"import http.server,threading,os,sys\n"+
		"s=http.server.HTTPServer(('127.0.0.1',"+fmt.Sprint(b.port)+"),http.server.SimpleHTTPRequestHandler)\n"+
		"threading.Timer(0.5,lambda:os._exit(1)).start()\ns.serve_forever()\"\n"))
	if out, err := b.run("update", "-url", r.srv.URL); err == nil {
		t.Fatalf("a crashing version was accepted:\n%s", out)
	}
	b.waitUp()
	assertAfterReturn(t, b, before)
}

func assertAfterReturn(t *testing.T, b *updateBox, dataBefore string) {
	t.Helper()
	if b.link("current") != "releases/v1" {
		t.Errorf("current = %q", b.link("current"))
	}
	if b.link("previous") != "" {
		t.Errorf("previous = %q, want none", b.link("previous"))
	}
	if _, err := os.Stat(filepath.Join(b.root, "releases/v2")); err == nil {
		t.Error("the broken version stays installed")
	}
	if b.dataSnapshot() != dataBefore {
		t.Error("data changed")
	}
}

func TestOneCommandGoesBackByHandAndForwardAgain(t *testing.T) {
	b := installedBox(t)
	before := b.dataSnapshot()
	r := newRelease(t, "v2", nil)
	if out, err := b.run("update", "-url", r.srv.URL); err != nil {
		t.Fatal(err, out)
	}

	if out, err := b.run("rollback"); err != nil {
		t.Fatal(err, out)
	}
	if b.link("current") != "releases/v1" || b.link("previous") != "releases/v2" {
		t.Errorf("after going back: current=%q previous=%q", b.link("current"), b.link("previous"))
	}
	b.waitUp()
	if b.dataSnapshot() != before {
		t.Error("going back changed the data")
	}
	if got := b.log("restarts"); got != "releases/v1\nreleases/v2\nreleases/v1\n" {
		t.Errorf("service started with %q", got)
	}

	if out, err := b.run("rollback"); err != nil {
		t.Fatal(err, out)
	}
	if b.link("current") != "releases/v2" {
		t.Errorf("going back twice: current=%q", b.link("current"))
	}
}

func TestGoingBackWithoutAPreviousVersionSaysSo(t *testing.T) {
	b := installedBox(t)
	out, err := b.run("rollback")
	if err == nil || !strings.Contains(out, "no previous version") {
		t.Fatalf("err=%v out=%s", err, out)
	}
	if got := b.log("restarts"); got != "releases/v1\n" {
		t.Errorf("service restarted: %q", got)
	}
}

func TestGoingBackToAVersionThatDoesNotStartKeepsTheCurrentOne(t *testing.T) {
	b := installedBox(t)
	r := newRelease(t, "v2", nil)
	if out, err := b.run("update", "-url", r.srv.URL); err != nil {
		t.Fatal(err, out)
	}
	writeFile(t, filepath.Join(b.root, "releases/v1/phoniego"), string(brokenProgram()), 0o755)
	if out, err := b.run("rollback"); err == nil {
		t.Fatalf("rollback to a broken version succeeded:\n%s", out)
	}
	b.waitUp()
	if b.link("current") != "releases/v2" || b.link("previous") != "releases/v1" {
		t.Errorf("current=%q previous=%q", b.link("current"), b.link("previous"))
	}
}

func TestOSUpdatesRunOnlyWhenAskedFor(t *testing.T) {
	b := installedBox(t)
	r := newRelease(t, "v2", nil)
	if out, err := b.run("update", "-url", r.srv.URL); err != nil {
		t.Fatal(err, out)
	}
	if log := b.log("apt.log"); log != "" {
		t.Errorf("apt ran without being asked: %q", log)
	}

	r3 := newRelease(t, "v3", nil)
	out, err := b.run("update", "-url", r3.srv.URL, "-os-updates")
	if err != nil {
		t.Fatal(err, out)
	}
	if log := b.log("apt.log"); log != "update\n-y upgrade\n" {
		t.Errorf("apt calls = %q", log)
	}
	if !strings.Contains(out, "cannot be undone") {
		t.Errorf("the output doesn't warn that OS updates can't be undone:\n%s", out)
	}
}

func TestFailedOSUpdatesChangeNothing(t *testing.T) {
	b := installedBox(t)
	before := b.dataSnapshot()
	writeFile(t, b.apt, "#!/bin/sh\nexit 100\n", 0o755)
	r := newRelease(t, "v2", nil)
	if out, err := b.run("update", "-url", r.srv.URL, "-os-updates"); err == nil {
		t.Fatalf("update succeeded though apt failed:\n%s", out)
	}
	assertUntouched(t, b, before)
}

func TestAPowerCutDuringAnEarlierUpdateLeavesABoxThatUpdates(t *testing.T) {
	b := installedBox(t)
	// What an update that lost power at different steps leaves behind.
	writeFile(t, filepath.Join(b.root, "download/phoniego-v2_linux_arm64"), "half", 0o644)
	writeFile(t, filepath.Join(b.root, "releases/v2.new/phoniego"), "half", 0o755)
	os.Symlink("releases/v2", filepath.Join(b.root, ".current.new"))
	if !b.running() {
		t.Fatal("the box with leftovers doesn't run")
	}
	r := newRelease(t, "v2", nil)
	if out, err := b.run("update", "-url", r.srv.URL); err != nil {
		t.Fatal(err, out)
	}
	if b.link("current") != "releases/v2" {
		t.Errorf("current = %q", b.link("current"))
	}
	if _, err := os.Stat(filepath.Join(b.root, "releases/v2.new")); err == nil {
		t.Error("leftover of the interrupted update stays")
	}
}

func TestEverySwitchLeavesALinkThatStarts(t *testing.T) {
	// Updating twice then going back: after each command "current" and
	// "previous" name complete folders with both programs.
	b := installedBox(t)
	check := func(step string) {
		for _, l := range []string{"current", "previous"} {
			if b.link(l) == "" {
				continue
			}
			for _, f := range []string{"phoniego", "mpd"} {
				if st, err := os.Stat(filepath.Join(b.root, l, f)); err != nil || st.Mode()&0o111 == 0 {
					t.Errorf("after %s: %s/%s: %v", step, l, f, err)
				}
			}
		}
	}
	r2, r3 := newRelease(t, "v2", nil), newRelease(t, "v3", nil)
	b.run("update", "-url", r2.srv.URL)
	check("update 1")
	b.run("update", "-url", r3.srv.URL)
	check("update 2")
	if rel, _ := os.ReadDir(filepath.Join(b.root, "releases")); len(rel) != 2 {
		t.Errorf("releases = %v, want only the current and the previous", rel)
	}
	b.run("rollback")
	check("rollback")
}

func TestUpdateMakesAReadOnlySystemWritableAndPutsItBack(t *testing.T) {
	b := installedBox(t)
	writeFile(t, b.proc, "/dev/mmcblk0p2 / ext4 ro,relatime 0 0\n", 0o644)
	r := newRelease(t, "v2", nil)
	if out, err := b.run("update", "-url", r.srv.URL); err != nil {
		t.Fatal(err, out)
	}
	if got := b.log("mount.log"); got != "-o remount,rw /\n-o remount,ro /\n" {
		t.Errorf("mount calls = %q", got)
	}
}

func TestUpdateWorksOnAReadOnlySystem(t *testing.T) {
	b := installedBox(t)
	writeFile(t, b.proc, "/dev/mmcblk0p2 / ext4 ro,relatime 0 0\n", 0o644)
	// The program folder can only be written after remounting.
	writeFile(t, b.mount, "#!/bin/sh\ncase $2 in remount,rw) chmod u+w "+b.root+";; remount,ro) chmod a-w "+b.root+";; esac\n", 0o755)
	if err := os.Chmod(b.root, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(b.root, 0o755) })
	r := newRelease(t, "v2", nil)
	if out, err := b.run("update", "-url", r.srv.URL); err != nil {
		t.Fatal(err, out)
	}
	if v, _ := os.Readlink(filepath.Join(b.root, "current")); v != "releases/v2" {
		t.Errorf("current = %q", v)
	}
}

func TestAWritableSystemIsLeftAlone(t *testing.T) {
	b := installedBox(t)
	r := newRelease(t, "v2", nil)
	if out, err := b.run("update", "-url", r.srv.URL); err != nil {
		t.Fatal(err, out)
	}
	if got := b.log("mount.log"); got != "" {
		t.Errorf("mount calls = %q", got)
	}
}

// readOnlyMounts are the mounts of a box with a read-only system.
const readOnlyMounts = "/dev/mmcblk0p2 / ext4 ro,noatime 0 0\n" +
	"/dev/mmcblk0p1 /boot/firmware vfat ro,relatime,errors=remount-ro 0 0\n" +
	"/dev/mmcblk0p3 /data ext4 rw,noatime 0 0\n"

func TestTheSystemIsReadOnlyAgainAfterEveryEnd(t *testing.T) {
	const once = "-o remount,rw /\n-o remount,ro /\n"
	for name, c := range map[string]struct {
		program []byte // of the new version, nil: the real one
		url     string // instead of the release's
		back    bool   // also goes back by hand
		ok      bool
		mounts  string
	}{
		"going back by hand":              {back: true, ok: true, mounts: once + once},
		"returning from a broken version": {program: brokenProgram(), mounts: once},
		"no connection":                   {url: "http://127.0.0.1:1", mounts: once},
	} {
		t.Run(name, func(t *testing.T) {
			b := installedBox(t)
			writeFile(t, b.proc, readOnlyMounts, 0o644)
			url := c.url
			if url == "" {
				url = newRelease(t, "v2", c.program).srv.URL
			}
			out, err := b.run("update", "-url", url)
			if err == nil && c.back {
				out, err = b.run("rollback")
			}
			if (err == nil) != c.ok {
				t.Fatalf("err=%v\n%s", err, out)
			}
			if got := b.log("mount.log"); got != c.mounts {
				t.Errorf("mount calls = %q, want %q", got, c.mounts)
			}
		})
	}
}

// A new kernel goes to the boot partition, and building its initramfs needs
// more space than the temporary folders in memory have.
func TestOSUpdatesCanWriteTheBootPartitionAndLargeTemporaryFiles(t *testing.T) {
	b := installedBox(t)
	writeFile(t, b.proc, readOnlyMounts, 0o644)
	dir := filepath.Dir(b.root)
	// apt writes to the log of mount too, which shows the order.
	writeFile(t, b.apt, "#!/bin/sh\necho apt >>"+dir+"/mount.log\ntouch \"$TMPDIR/x\" && echo \"$TMPDIR\" >>"+dir+"/tmpdirs\n", 0o755)
	r := newRelease(t, "v2", nil)
	if out, err := b.run("update", "-url", r.srv.URL, "-os-updates"); err != nil {
		t.Fatal(err, out)
	}
	const apt = "-o remount,rw /boot/firmware\napt\n-o remount,ro /boot/firmware\n"
	want := "-o remount,rw /\n" + apt + apt + "-o remount,ro /\n"
	if got := b.log("mount.log"); got != want {
		t.Errorf("calls = %q, want %q", got, want)
	}
	for _, d := range strings.Fields(b.log("tmpdirs")) {
		if !strings.HasPrefix(d, b.root+"/") {
			t.Errorf("temporary files of apt are in %s, not on the system partition", d)
		}
	}
	if b.log("tmpdirs") == "" {
		t.Error("apt has no usable temporary folder")
	}
	if entries, _ := os.ReadDir(b.root); len(entries) != 3 { // releases, current, previous
		t.Errorf("leftovers in the program folder: %v", entries)
	}
}

// Programs that still run with files the OS updates replaced keep the system
// from becoming read-only.
func TestUpdateSaysIfTheSystemStaysWritable(t *testing.T) {
	b := installedBox(t)
	writeFile(t, b.proc, readOnlyMounts, 0o644)
	writeFile(t, b.mount, "#!/bin/sh\ncase $2 in remount,ro) echo 'mount point is busy' >&2; exit 32;; esac\n", 0o755)
	r := newRelease(t, "v2", nil)
	out, err := b.run("update", "-url", r.srv.URL)
	if err != nil {
		t.Fatalf("the update itself worked: %v\n%s", err, out)
	}
	if !strings.Contains(out, "mount point is busy") || !strings.Contains(out, "sudo reboot") {
		t.Errorf("the output doesn't say that the system is still writable and what to do:\n%s", out)
	}
}
