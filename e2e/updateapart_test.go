package e2e

// Updates, uploads and the idle shutdown keep out of each other's way.

import (
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// noLeftovers fails if an upload left something in the temporary folder.
func noLeftovers(t *testing.T, data string) {
	t.Helper()
	if left := tree(t, filepath.Join(data, "uploads")); len(left) != 0 {
		t.Fatalf("leftovers in the temporary folder: %v", left)
	}
}

// killUpdater ends the updater that was started from the web UI.
func (b *updateBox) killUpdater() {
	b.t.Helper()
	if err := exec.Command("kill", "-9", "--", "-"+strings.TrimSpace(b.log("updater.pid"))).Run(); err != nil {
		b.t.Fatal(err)
	}
}

func TestInstallingIsRefusedDuringAnUpload(t *testing.T) {
	site := newReleaseSite(t)
	b := webBox(t, site)
	br := newBrowser(t)

	u := startSlowUpload(t, b.client(), b.data, "Slow", "a.flac")
	code, body := br.post(b.client(), "/api/update/install", "version", "v2.0.0")
	if code != http.StatusConflict || !strings.Contains(body, "upload_running") {
		t.Fatalf("install during an upload: %d %s", code, body)
	}
	if s := next(t, b.client().events()); s.Update.Operation != nil || s.Update.Result != nil {
		t.Fatalf("an updater ran: %+v", s.Update)
	}
	if r := u.finish(t); r.Status != 200 {
		t.Fatalf("upload: %+v", r)
	}
	// The upload is over, so the update starts; it finds no release.
	install(t, br, b, "v2.0.0")
	b.waitResult("failed")

	// Also an upload that failed is over.
	u = startSlowUpload(t, b.client(), b.data, "Half", "a.flac")
	u.pw.CloseWithError(io.ErrUnexpectedEOF)
	<-u.done
	waitForNoUpload(t, b.data)
	install(t, br, b, "v2.0.0")
	b.waitResult("failed")
}

func TestGoingBackIsRefusedDuringAnUpload(t *testing.T) {
	site := newReleaseSite(t)
	b := webBox(t, site)
	updateOverSSH(t, b)
	br := newBrowser(t)

	u := startSlowUpload(t, b.client(), b.data, "Slow", "a.flac")
	http.DefaultClient.CloseIdleConnections()
	code, body := br.post(b.client(), "/api/update/rollback")
	if code != http.StatusConflict || !strings.Contains(body, "upload_running") {
		t.Fatalf("going back during an upload: %d %s", code, body)
	}
	if b.link("current") != "releases/v2" {
		t.Fatalf("current = %q", b.link("current"))
	}
	if r := u.finish(t); r.Status != 200 {
		t.Fatalf("upload: %+v", r)
	}
	// The upload is over, so the box goes back.
	goBack(t, br, b)
	b.waitBack("rolled_back", "v1")
}

func TestUploadingIsRefusedDuringAnUpdate(t *testing.T) {
	site := newReleaseSite(t)
	site.publish("v2.0.0", newRelease(t, "v2.0.0", nil))
	b := webBox(t, site)
	br := newBrowser(t)
	music := filepath.Join(b.data, "music")
	s := song(t)
	refused := func() {
		t.Helper()
		http.DefaultClient.CloseIdleConnections()
		r := b.client().upload(t, "New", upFile{"a.flac", s})
		if r.Status != http.StatusConflict || r.Error != "update_running" || r.Message == "" {
			t.Fatalf("upload during an update: %+v", r)
		}
		noLeftovers(t, b.data)
		if _, err := os.Stat(filepath.Join(music, "New")); err == nil {
			t.Fatal("the folder was created")
		}
	}
	accepted := func(folder string) {
		t.Helper()
		http.DefaultClient.CloseIdleConnections()
		if r := b.client().upload(t, folder, upFile{"a.flac", s}); r.Status != 200 {
			t.Fatalf("upload after the update: %+v", r)
		}
	}

	// Started in the web UI, and killed.
	site.hold()
	install(t, br, b, "v2.0.0")
	refused()
	b.killUpdater()
	b.waitResult("failed")
	site.open()
	accepted("One")

	// Started over SSH, and failed.
	damaged := newRelease(t, "v3.0.0", nil)
	writeFile(t, filepath.Join(damaged.dir, "phoniego-v3.0.0_linux_arm64"), "damaged", 0o755)
	url, open := gatedRelease(t, damaged)
	u := b.start("update", "-url", url, "-version", "v3.0.0")
	b.waitPhase("downloading")
	refused()
	open()
	if out, err := u.wait(t); err == nil {
		t.Fatal(out)
	}
	b.waitResult("damaged_download")
	accepted("Two")
}

func TestAnUpdateOverSSHStartsDuringAnUpload(t *testing.T) {
	site := newReleaseSite(t)
	b := webBox(t, site)
	u := startSlowUpload(t, b.client(), b.data, "Slow", "a.flac")
	url, open := gatedRelease(t, newRelease(t, "v2.0.0", nil))
	up := b.start("update", "-url", url)
	b.waitPhase("downloading")
	if r := u.finish(t); r.Status != 200 {
		t.Fatalf("upload: %+v", r)
	}
	open()
	if out, err := up.wait(t); err != nil {
		t.Fatal(err, out)
	}
}

func TestNoIdleShutdownDuringAnUpdate(t *testing.T) {
	site := newReleaseSite(t)
	site.publish("v2.0.0", newRelease(t, "v2.0.0", nil))
	b := webBox(t, site)
	site.hold()
	install(t, newBrowser(t), b, "v2.0.0")
	b.waitPhase("downloading")
	ev := b.client().events()
	next(t, ev)
	advance(b.client(), "2h")
	notPoweredOff(t, b.client(), b.data)

	// Idle time counts from the end of the update.
	b.killUpdater()
	waitFor(t, ev, "the end", func(s state) bool { return s.Update.Operation == nil })
	advance(b.client(), "29m")
	notPoweredOff(t, b.client(), b.data)
	advance(b.client(), "1m")
	waitFor(t, ev, "power off", func(s state) bool { return s.PowerOff })
}

func TestShuttingDownByHandWorksDuringAnUpdate(t *testing.T) {
	site := newReleaseSite(t)
	site.publish("v2.0.0", newRelease(t, "v2.0.0", nil))
	for name, shutDown := range map[string]func(b *box){
		// The installed box has this shutdown card.
		"card":   func(b *box) { advance(b, "6s"); b.post("/dev/place", "id", "04AA") },
		"button": func(b *box) { tapButton(b, "off") },
		"web UI": func(b *box) { b.post("/api/command", "name", "shutdown") },
	} {
		t.Run(name, func(t *testing.T) {
			b := webBox(t, site)
			writeSettings(t, b.data, `{"version":1,"startup_volume":20,"max_volume":55,"startup_sound":false,"buttons":[{"name":"off","pin":16,"short":"shutdown"}]}`)
			b.restart()
			site.hold()
			install(t, newBrowser(t), b, "v2.0.0")
			b.waitPhase("downloading")
			ev := b.client().events()
			next(t, ev)
			shutDown(b.client())
			waitFor(t, ev, "power off", func(s state) bool { return s.PowerOff })
		})
	}
}

// Playback, cards and buttons work while the new version downloads.
func TestTheBoxPlaysWhileTheNewVersionDownloads(t *testing.T) {
	site := newReleaseSite(t)
	site.publish("v2.0.0", newRelease(t, "v2.0.0", nil))
	b := webBox(t, site)
	makeMusic(t, filepath.Join(b.data, "music"), "Story/01.flac")
	makeMusic(t, filepath.Join(b.data, "music"), "Story/02.flac")
	writeCards(t, b.data, storyCard)
	writeSettings(t, b.data, `{"version":1,"startup_volume":20,"max_volume":55,"startup_sound":false,"buttons":[{"name":"next","pin":16,"short":"next"}]}`)
	b.restart()
	site.hold()
	install(t, newBrowser(t), b, "v2.0.0")
	b.waitPhase("downloading")

	box := b.client()
	ev := box.events()
	next(t, ev)
	playing(t, box, ev)
	tapButton(box, "next")
	s := waitFor(t, ev, "the next song", func(s state) bool { return s.Song != nil && s.Song.File == "Story/02.flac" })
	if s.Playback != "play" || s.Update.Operation == nil || s.Update.Operation.Phase != "downloading" {
		t.Fatalf("while downloading: %s %+v", s.Playback, s.Update.Operation)
	}
	box.post("/api/command", "name", "play_pause")
	waitFor(t, ev, "pause", func(s state) bool { return s.Playback == "pause" })
}
