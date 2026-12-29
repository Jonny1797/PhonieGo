package e2e

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func goBack(t *testing.T, br *browser, b *updateBox) {
	t.Helper()
	// A connection to the program before a restart can't be used again.
	http.DefaultClient.CloseIdleConnections()
	if code, body := br.post(b.client(), "/api/update/rollback"); code != 200 {
		t.Fatalf("go back: %d %s", code, body)
	}
}

// updateOverSSH installs v2 and waits until the web UI knows about it.
func updateOverSSH(t *testing.T, b *updateBox) {
	t.Helper()
	r := newRelease(t, "v2", nil)
	if out, err := b.run("update", "-url", r.srv.URL); err != nil {
		t.Fatal(err, out)
	}
	b.waitResult("updated")
}

// waitBack waits until going back ended with result and version runs.
func (b *updateBox) waitBack(result, version string) state {
	b.t.Helper()
	return b.waitState("going back: "+result+" at "+version, func(s state) bool {
		return s.Update.Operation == nil && s.Update.Result != nil && s.Update.Result.Operation == "rollback" &&
			s.Update.Result.Result == result && s.Update.Version == version
	})
}

func TestGoingBackFromTheWebUIAndForwardAgainKeepsEverything(t *testing.T) {
	site := newReleaseSite(t)
	b := webBox(t, site, "-stable", "3s")
	updateOverSSH(t, b)
	owner := newBrowser(t)
	http.DefaultClient.CloseIdleConnections()
	if code, body := owner.post(b.client(), "/api/pin/set", "pin", testPIN); code != 200 {
		t.Fatalf("set: %d %s", code, body)
	}
	before := b.dataSnapshot()
	if code, body := newBrowser(t).post(b.client(), "/api/update/rollback"); code != http.StatusForbidden {
		t.Fatalf("a locked browser goes back: %d %s", code, body)
	}
	ev := b.client().events()

	goBack(t, owner, b)
	s := waitFor(t, ev, "going back", func(s state) bool { return s.Update.Operation != nil })
	if s.Update.Operation.Operation != "rollback" || s.Update.Operation.To != "v1" || s.Update.Result != nil {
		t.Fatalf("update: %+v %+v", s.Update, s.Update.Operation)
	}
	// Nothing else starts meanwhile.
	s = b.waitState("the previous version", func(s state) bool { return s.Update.Version == "v1" })
	if s.Update.Operation == nil {
		t.Fatalf("during the check: %+v", s.Update)
	}
	http.DefaultClient.CloseIdleConnections()
	for _, path := range []string{"/api/update/rollback", "/api/update/install"} {
		if code, body := owner.post(b.client(), path, "version", "v3.0.0"); code != http.StatusConflict || !strings.Contains(body, "update_running") {
			t.Errorf("%s while going back: %d %s", path, code, body)
		}
	}
	if s = b.waitBack("rolled_back", "v1"); s.Update.Previous != "v2" || b.link("current") != "releases/v1" {
		t.Fatalf("after going back: %+v, current %s", s.Update, b.link("current"))
	}

	// Once more returns to the newer version, and the browser is still unlocked.
	goBack(t, owner, b)
	if s = b.waitBack("rolled_back", "v2"); s.Update.Previous != "v1" {
		t.Fatalf("forward again: %+v", s.Update)
	}
	if b.dataSnapshot() != before {
		t.Error("data, settings or PIN changed")
	}
}

func TestGoingBackToAVersionThatDoesNotStartIsShown(t *testing.T) {
	site := newReleaseSite(t)
	b := webBox(t, site)
	updateOverSSH(t, b)
	writeFile(t, filepath.Join(b.root, "releases/v1/phoniego"), string(brokenProgram()), 0o755)
	before := b.dataSnapshot()
	goBack(t, newBrowser(t), b)
	s := b.waitBack("start_failed", "v2")
	if s.Update.Previous != "v1" || s.Update.Result.To != "v1" || b.link("current") != "releases/v2" {
		t.Fatalf("after returning: %+v, current %s", s.Update, b.link("current"))
	}
	if b.dataSnapshot() != before {
		t.Error("data changed")
	}
}

func TestGoingBackIsRefusedWithoutAPreviousVersion(t *testing.T) {
	site := newReleaseSite(t)
	b := webBox(t, site)
	if code, body := newBrowser(t).post(b.client(), "/api/update/rollback"); code != http.StatusConflict || !strings.Contains(body, "no_previous_version") {
		t.Fatalf("go back: %d %s", code, body)
	}
	if s := next(t, b.client().events()); s.Update.Operation != nil || s.Update.Result != nil {
		t.Errorf("update: %+v", s.Update)
	}

	data, music := setup(t)
	laptop := start(t, data, music, "-systemd-run", "false")
	if code, body := newBrowser(t).post(laptop, "/api/update/rollback"); code != http.StatusConflict || !strings.Contains(body, "update_unavailable") {
		t.Errorf("outside an installed box: %d %s", code, body)
	}
}
