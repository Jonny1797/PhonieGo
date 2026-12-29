package e2e

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// releaseSite stands in for GitHub: it serves published releases by their
// version and as the latest one.
type releaseSite struct {
	url  string // the -release-url
	mu   sync.Mutex
	dirs map[string]string // by version; "latest" too
	// hold, if set, keeps back the download of the program.
	held chan struct{}
}

func newReleaseSite(t *testing.T) *releaseSite {
	t.Helper()
	s := &releaseSite{dirs: map[string]string{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/releases/")
		version, file, ok := strings.Cut(strings.TrimPrefix(path, "download/"), "/")
		if l, isLatest := strings.CutPrefix(path, "latest/download/"); isLatest {
			version, file, ok = "latest", l, true
		}
		s.mu.Lock()
		dir, held := s.dirs[version], s.held
		s.mu.Unlock()
		if !ok || dir == "" {
			http.NotFound(w, r)
			return
		}
		if held != nil && strings.HasPrefix(file, "phoniego-") {
			select {
			case <-held:
			case <-r.Context().Done():
				return
			}
		}
		http.ServeFile(w, r, filepath.Join(dir, file))
	}))
	s.url = srv.URL + "/releases"
	t.Cleanup(func() { s.open(); srv.Close() })
	return s
}

// publish makes r the release of version and the latest one.
func (s *releaseSite) publish(version string, r *releaseFiles) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dirs[version], s.dirs["latest"] = r.dir, r.dir
}

func (s *releaseSite) hold() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.held = make(chan struct{})
}

func (s *releaseSite) open() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.held != nil {
		close(s.held)
		s.held = nil
	}
}

// webBox is an installed box that can update itself from the web UI. The
// program that starts the updater outside the service is a script that starts
// it as a detached process, with the flags that keep it in the test's folder.
func webBox(t *testing.T, site *releaseSite, updaterFlags ...string) *updateBox {
	t.Helper()
	b := installedBox(t)
	dir := filepath.Dir(b.root)
	flags := append([]string{"-systemctl", b.systemd, "-health-url", b.url(), "-health-wait", "10s", "-stable", "1s",
		"-apt", b.apt, "-mount", b.mount, "-proc-mounts", b.proc}, updaterFlags...)
	starter := filepath.Join(dir, "systemd-run")
	writeFile(t, starter, `#!/bin/bash
# Stands in for systemd-run: starts what follows "--" detached from the caller.
while [ "$1" != -- ]; do shift; done
shift
setsid "$@" `+strings.Join(flags, " ")+` >/dev/null 2>&1 </dev/null &
echo $! >`+dir+`/updater.pid
`, 0o755)
	t.Cleanup(func() {
		if pid := strings.TrimSpace(b.log("updater.pid")); pid != "" {
			exec.Command("kill", "--", "-"+pid).Run()
		}
	})
	writeFile(t, filepath.Join(dir, "flags"), "-status-dir "+b.status+" -systemd-run "+starter+" -release-url "+site.url, 0o644)
	b.restart()
	return b
}

// restart restarts the service, as after a change of its flags.
func (b *updateBox) restart() {
	b.t.Helper()
	if out, err := exec.Command(b.systemd, "restart", "phoniego").CombinedOutput(); err != nil {
		b.t.Fatal(string(out))
	}
	b.waitUp()
	http.DefaultClient.CloseIdleConnections()
}

// client is the running box for the requests and events of a web client.
func (b *updateBox) client() *box {
	return &box{t: b.t, base: strings.TrimSuffix(b.url(), "/")}
}

// waitState waits for a state that a client gets that connects only then. The
// box may restart meanwhile.
func (b *updateBox) waitState(what string, pred func(state) bool) state {
	b.t.Helper()
	var last state
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		resp, err := http.Get(b.url() + "api/events")
		if err != nil {
			continue
		}
		s, ok := firstState(resp)
		if !ok {
			continue
		}
		if last = s; pred(s) {
			return s
		}
	}
	b.t.Fatalf("timed out waiting for %s; last update: %+v\nupdater: %s", what, last.Update, b.output())
	return state{}
}

func (b *updateBox) waitResult(result string) state {
	b.t.Helper()
	return b.waitState("result "+result, func(s state) bool {
		return s.Update.Operation == nil && s.Update.Result != nil && s.Update.Result.Result == result
	})
}

func (b *updateBox) waitPhase(phase string) state {
	b.t.Helper()
	return b.waitState("phase "+phase, func(s state) bool {
		return s.Update.Operation != nil && s.Update.Operation.Phase == phase
	})
}

func install(t *testing.T, br *browser, b *updateBox, version string) {
	t.Helper()
	// A connection to the program before a restart can't be used again.
	http.DefaultClient.CloseIdleConnections()
	if code, body := br.post(b.client(), "/api/update/install", "version", version); code != 200 {
		t.Fatalf("install %s: %d %s", version, code, body)
	}
}

func TestInstallingFromTheWebUIInstallsTheOfferedVersionAndKeepsEverything(t *testing.T) {
	site := newReleaseSite(t)
	site.publish("v2.0.0", newRelease(t, "v2.0.0", nil))
	b := webBox(t, site, "-stable", "3s")
	owner := newBrowser(t)
	if code, body := owner.post(b.client(), "/api/pin/set", "pin", testPIN); code != 200 {
		t.Fatalf("set: %d %s", code, body)
	}
	if got := check(t, owner, b.client()); got.Version != "v2.0.0" {
		t.Fatalf("offered %+v", got)
	}
	before := b.dataSnapshot()
	// Published after the offer: not what was confirmed.
	site.publish("v3.0.0", newRelease(t, "v3.0.0", nil))
	site.hold()
	ev := b.client().events()

	install(t, owner, b, "v2.0.0")
	s := waitFor(t, ev, "downloading", func(s state) bool {
		return s.Update.Operation != nil && s.Update.Operation.Phase == "downloading" && s.Update.Operation.To == "v2.0.0"
	})
	if s.Update.Operation.Operation != "update" || s.Update.Result != nil || s.Update.Version != "v1" {
		t.Fatalf("update: %+v %+v", s.Update, s.Update.Operation)
	}
	if code, body := owner.post(b.client(), "/api/update/install", "version", "v2.0.0"); code != http.StatusConflict {
		t.Fatalf("second install: %d %s", code, body)
	}
	// The box works as usual while it downloads.
	b.client().post("/dev/place", "id", "0BEE")
	waitFor(t, ev, "the card", func(s state) bool { return s.UnknownCard == "0BEE" })
	site.open()

	// The new version answers, but the updater hasn't finished its check.
	s = b.waitState("the new version", func(s state) bool { return s.Update.Version == "v2.0.0" })
	if s.Update.Result != nil || s.Update.Operation == nil || s.Update.Operation.Phase != "restarting" || s.Update.Previous != "v1" {
		t.Fatalf("during the check: %+v", s.Update)
	}
	s = b.waitResult("updated")
	if s.Update.Version != "v2.0.0" || s.Update.Previous != "v1" || b.link("current") != "releases/v2.0.0" {
		t.Fatalf("after the update: %+v, current %s", s.Update, b.link("current"))
	}
	if b.dataSnapshot() != before {
		t.Error("data, settings or PIN changed")
	}
	// The same browser is still unlocked.
	if code, body := owner.post(b.client(), "/api/update/check"); code != 200 {
		t.Errorf("check after the update: %d %s", code, body)
	}
	if code, body := newBrowser(t).post(b.client(), "/api/update/install", "version", "v3.0.0"); code != http.StatusForbidden {
		t.Errorf("a locked browser installs: %d %s", code, body)
	}
	_, log := owner.get(b.client(), "/api/log")
	if !strings.Contains(log, "Now running v2.0.0") {
		t.Errorf("the log has no output of the updater:\n%s", log)
	}
}

func TestOnlyAValidAndNotOlderVersionIsInstalled(t *testing.T) {
	site := newReleaseSite(t)
	data, music := setup(t)
	status := t.TempDir()
	b := startProgram(t, installed(t, "v1.2.0", ""), data, music, "-status-dir", status,
		"-systemd-run", "false", "-release-url", site.url)
	for _, v := range []string{"", "latest", "v2", "2.0.0", "v2.0.0/../x", "v1.1.0", "v1.2.0-rc.1"} {
		if code, body := newBrowser(t).post(b, "/api/update/install", "version", v); code != http.StatusBadRequest {
			t.Errorf("%q: %d %s", v, code, body)
		}
	}
	// An updater that can't be started is an error, and another try is possible.
	for range 2 {
		if code, body := newBrowser(t).post(b, "/api/update/install", "version", "v2.0.0"); code != 500 {
			t.Errorf("without an updater: %d %s", code, body)
		}
	}
	if u := next(t, b.events()).Update; u.Operation != nil || u.Result != nil {
		t.Errorf("update: %+v", u)
	}
}

func TestInstallingIsUnavailableOutsideAnInstalledBox(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music, "-systemd-run", "false")
	if code, body := newBrowser(t).post(b, "/api/update/install", "version", "v2.0.0"); code != http.StatusConflict {
		t.Fatalf("install: %d %s", code, body)
	}
}

func TestEachFailureIsShownAndAnotherTryWorks(t *testing.T) {
	site := newReleaseSite(t)
	b := webBox(t, site)
	br := newBrowser(t)
	before := b.dataSnapshot()

	// Nothing to download: the release has gone.
	install(t, br, b, "v2.0.0")
	b.waitResult("failed")

	damaged := newRelease(t, "v2.0.0", nil)
	writeFile(t, filepath.Join(damaged.dir, "phoniego-v2.0.0_linux_arm64"), "damaged", 0o755)
	site.publish("v2.0.0", damaged)
	install(t, br, b, "v2.0.0")
	b.waitResult("damaged_download")

	site.publish("v2.0.0", newRelease(t, "v2.0.0", brokenProgram()))
	install(t, br, b, "v2.0.0")
	s := b.waitResult("start_failed")
	if s.Update.Version != "v1" || s.Update.Previous != "" || s.Update.Result.To != "v2.0.0" {
		t.Fatalf("after going back: %+v %+v", s.Update, s.Update.Result)
	}

	// The updater is killed during the download.
	site.publish("v2.0.0", newRelease(t, "v2.0.0", nil))
	site.hold()
	install(t, br, b, "v2.0.0")
	b.waitPhase("downloading")
	if err := exec.Command("kill", "-9", "--", "-"+strings.TrimSpace(b.log("updater.pid"))).Run(); err != nil {
		t.Fatal(err)
	}
	b.waitResult("failed")
	site.open()

	if b.dataSnapshot() != before {
		t.Error("data changed")
	}
	install(t, br, b, "v2.0.0")
	if s := b.waitResult("updated"); s.Update.Version != "v2.0.0" {
		t.Fatalf("after the last try: %+v", s.Update)
	}
}

func TestNoConnectionIsShown(t *testing.T) {
	site := newReleaseSite(t)
	site.url = fmt.Sprintf("http://127.0.0.1:%d/releases", freePort(t))
	b := webBox(t, site)
	install(t, newBrowser(t), b, "v2.0.0")
	if s := b.waitResult("no_connection"); s.Update.Version != "v1" {
		t.Fatalf("update: %+v", s.Update)
	}
}

func TestTheResultStaysUntilItIsDismissedForAllBrowsers(t *testing.T) {
	site := newReleaseSite(t)
	b := webBox(t, site)
	br := newBrowser(t)
	install(t, br, b, "v2.0.0")
	b.waitResult("failed")
	b.restart()
	b.waitResult("failed")

	one, two := b.client().events(), b.client().events()
	dismiss := func() {
		t.Helper()
		http.DefaultClient.CloseIdleConnections()
		if code, body := newBrowser(t).post(b.client(), "/api/update/dismiss"); code != 200 {
			t.Fatalf("dismiss: %d %s", code, body)
		}
	}
	dismiss()
	for _, ev := range []<-chan state{one, two} {
		waitFor(t, ev, "no result", func(s state) bool { return s.Update.Result == nil })
	}
	b.restart()
	if s := next(t, b.client().events()); s.Update.Result != nil {
		t.Fatalf("a dismissed result is back: %+v", s.Update.Result)
	}

	// The next run is a new one, even if it ends the same way. Dismissing
	// while it runs changes nothing.
	damaged := newRelease(t, "v2.0.0", nil)
	writeFile(t, filepath.Join(damaged.dir, "phoniego-v2.0.0_linux_arm64"), "damaged", 0o755)
	site.publish("v2.0.0", damaged)
	site.hold()
	install(t, br, b, "v2.0.0")
	b.waitPhase("downloading")
	dismiss()
	b.waitPhase("downloading")
	site.open()
	b.waitResult("damaged_download")
}

func TestAnUpdateOverSSHIsShownInTheSameWay(t *testing.T) {
	site := newReleaseSite(t)
	b := webBox(t, site)
	ev := b.client().events()
	if s := next(t, ev); s.Update.Operation != nil || s.Update.Result != nil {
		t.Fatalf("update: %+v", s.Update)
	}
	url, open := gatedRelease(t, newRelease(t, "v2.0.0", nil))
	u := b.start("update", "-url", url)
	waitFor(t, ev, "downloading", func(s state) bool {
		return s.Update.Operation != nil && s.Update.Operation.Phase == "downloading"
	})
	if code, body := newBrowser(t).post(b.client(), "/api/update/install", "version", "v2.0.0"); code != http.StatusConflict {
		t.Fatalf("install during an update over SSH: %d %s", code, body)
	}
	open()
	if out, err := u.wait(t); err != nil {
		t.Fatal(err, out)
	}
	if s := b.waitResult("updated"); s.Update.Version != "v2.0.0" || s.Update.Previous != "v1" {
		t.Fatalf("update: %+v", s.Update)
	}

	// A run that ends without a restart of the program.
	ev = b.client().events()
	if out, err := b.run("update", "-url", url); err != nil {
		t.Fatal(err, out)
	}
	s := waitFor(t, ev, "already running", func(s state) bool {
		return s.Update.Result != nil && s.Update.Result.Result == "already_running"
	})
	if s.Update.Previous != "v1" {
		t.Errorf("previous = %q", s.Update.Previous)
	}
	// What a run changes without restarting the program shows too.
	if err := os.Remove(filepath.Join(b.root, "previous")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ev, "no previous version", func(s state) bool { return s.Update.Previous == "" })
}

// firstState reads the state the box pushes first and closes the stream.
func firstState(resp *http.Response) (state, bool) {
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		if d, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
			var s state
			return s, json.Unmarshal([]byte(d), &s) == nil && s.Update != nil
		}
	}
	return state{}, false
}

func TestAnUpdateOverSSHThatGetsInFirstRefusesTheRequest(t *testing.T) {
	site := newReleaseSite(t)
	site.publish("v2.0.0", newRelease(t, "v2.0.0", nil))
	b := webBox(t, site)
	url, open := gatedRelease(t, newRelease(t, "v3.0.0", nil))
	// The run over SSH takes the lock after the request found it free.
	starter := filepath.Join(filepath.Dir(b.root), "systemd-run")
	script, err := os.ReadFile(starter)
	if err != nil {
		t.Fatal(err)
	}
	ssh := strings.Join(b.command("update", "-url", url).Args, " ")
	writeFile(t, starter, strings.Replace(string(script), "while [", "setsid "+ssh+` >/dev/null 2>&1 </dev/null &
until grep -q '"downloading"' `+b.status+`/status.json 2>/dev/null; do sleep 0.05; done
while [`, 1), 0o755)

	code, body := newBrowser(t).post(b.client(), "/api/update/install", "version", "v2.0.0")
	if code != http.StatusConflict || !strings.Contains(body, "update_running") {
		t.Errorf("install: %d %s", code, body)
	}
	open()
	if s := b.waitResult("updated"); s.Update.Version != "v3.0.0" {
		t.Fatalf("after the run over SSH: %+v", s.Update)
	}
}

func TestAnUpdaterThatDoesNotStartInTimeIsCancelled(t *testing.T) {
	data, music := setup(t)
	dir := t.TempDir()
	// A unit that is only queued: it would start long after the request.
	starter, systemctl := filepath.Join(dir, "systemd-run"), filepath.Join(dir, "systemctl")
	writeFile(t, starter, `#!/bin/bash
for a; do case $a in --unit=*) echo "${a#--unit=}" >`+dir+`/unit ;; esac; done
setsid sleep 300 >/dev/null 2>&1 </dev/null &
echo $! >`+dir+`/queued.pid
`, 0o755)
	writeFile(t, systemctl, `#!/bin/bash
[ "$1" = stop ] && [ "$2" = "$(cat `+dir+`/unit)" ] && kill $(cat `+dir+`/queued.pid)
`, 0o755)
	queued := func() bool {
		pid, _ := os.ReadFile(filepath.Join(dir, "queued.pid"))
		state, _ := exec.Command("ps", "-o", "stat=", "-p", strings.TrimSpace(string(pid))).Output()
		return len(state) > 0 && state[0] != 'Z'
	}
	t.Cleanup(func() { exec.Command("sh", "-c", "kill $(cat "+dir+"/queued.pid)").Run() })
	b := startProgram(t, installed(t, "v1.2.0", ""), data, music, "-status-dir", t.TempDir(),
		"-systemd-run", starter, "-systemctl", systemctl)

	if code, body := newBrowser(t).post(b, "/api/update/install", "version", "v2.0.0"); code != 500 {
		t.Fatalf("install: %d %s", code, body)
	}
	if queued() {
		t.Error("the updater can still start, after uploads are allowed again")
	}
}

func TestEveryClientHearsOfTheRestartBeforeIt(t *testing.T) {
	site := newReleaseSite(t)
	site.publish("v2.0.0", newRelease(t, "v2.0.0", nil))
	b := webBox(t, site)
	br := newBrowser(t)
	restarting := func(s state) bool { return s.Update.Operation != nil && s.Update.Operation.Phase == "restarting" }

	ev := b.client().events()
	install(t, br, b, "v2.0.0")
	waitFor(t, ev, "restarting", restarting)
	b.waitResult("updated")

	ev = b.client().events()
	goBack(t, br, b)
	waitFor(t, ev, "restarting to go back", restarting)
	b.waitResult("rolled_back")
}
