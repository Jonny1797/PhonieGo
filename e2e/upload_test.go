package e2e

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// song returns the bytes of a short FLAC file.
func song(t *testing.T) []byte {
	t.Helper()
	dir := t.TempDir()
	makeMusic(t, dir, "x.flac")
	b, err := os.ReadFile(filepath.Join(dir, "x.flac"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type upFile struct {
	name string
	data []byte
}

// writeForm writes the folder field and the files the way the web UI sends them.
func writeForm(mw *multipart.Writer, folder string, files []upFile) error {
	if err := mw.WriteField("folder", folder); err != nil {
		return err
	}
	for _, f := range files {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", `form-data; name="files"; filename="`+f.name+`"`)
		h.Set("Content-Type", "application/octet-stream")
		w, err := mw.CreatePart(h)
		if err != nil {
			return err
		}
		if _, err := w.Write(f.data); err != nil {
			return err
		}
	}
	return mw.Close()
}

type upResult struct {
	Status  int
	Error   string   `json:"error"`
	Files   []string `json:"files"`
	Message string   `json:"message"`
}

func (b *box) upload(t *testing.T, folder string, files ...upFile) upResult {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := writeForm(mw, folder, files); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(b.base+"/api/upload", mw.FormDataContentType(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	r := upResult{Status: resp.StatusCode}
	json.NewDecoder(resp.Body).Decode(&r)
	return r
}

func (b *box) browse(t *testing.T, folder string) browseResult {
	t.Helper()
	resp, err := http.Get(b.base + "/api/library/browse?folder=" + url.QueryEscape(folder))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var r browseResult
	json.NewDecoder(resp.Body).Decode(&r)
	return r
}

func (r browseResult) hasSong(file string) bool {
	for _, s := range r.Songs {
		if s.File == file {
			return true
		}
	}
	return false
}

// tree lists every file below dir.
func tree(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			out = append(out, rel)
		}
		return nil
	})
	return out
}

func TestUploadSeveralFilesIntoANewFolder(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	s := song(t)
	r := b.upload(t, "Fairy Tales", upFile{"one.flac", s}, upFile{"two.flac", s})
	if r.Status != 200 {
		t.Fatalf("upload: %+v", r)
	}
	// The scan is done when the upload returns.
	got := b.browse(t, "Fairy Tales")
	if !got.hasSong("Fairy Tales/one.flac") || !got.hasSong("Fairy Tales/two.flac") {
		t.Fatalf("songs after upload: %+v", got.Songs)
	}
	if left := tree(t, filepath.Join(data, "uploads")); len(left) != 0 {
		t.Fatalf("leftovers in the temporary folder: %v", left)
	}
}

func TestUploadAWholeFolderIntoAnExistingFolder(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	s := song(t)
	// A browser sends the relative path of each file of a chosen folder.
	r := b.upload(t, "Story", upFile{"Part 2/a.flac", s}, upFile{"Part 2/b.flac", s}, upFile{"Part 2/cover.jpg", []byte("x")})
	if r.Status != 200 {
		t.Fatalf("upload: %+v", r)
	}
	if got := b.browse(t, "Story/Part 2"); !got.hasSong("Story/Part 2/a.flac") || !got.hasSong("Story/Part 2/b.flac") {
		t.Fatalf("songs: %+v", got.Songs)
	}
	if got := b.browse(t, "Story"); !got.hasSong("Story/01.flac") {
		t.Fatalf("the old song is gone: %+v", got.Songs)
	}
}

func TestUploadRefusesUnsupportedFilesAndNamesThem(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	s := song(t)
	r := b.upload(t, "Mixed", upFile{"ok.flac", s}, upFile{"notes.txt", []byte("hi")}, upFile{"sub/virus.exe", []byte("MZ")}, upFile{"last.flac", s})
	if r.Status != http.StatusUnsupportedMediaType {
		t.Fatalf("status %d: %+v", r.Status, r)
	}
	if strings.Join(r.Files, ",") != "notes.txt,sub/virus.exe" || !strings.Contains(r.Message, "notes.txt") || !strings.Contains(r.Message, "virus.exe") {
		t.Fatalf("the refusal doesn't name the files: %+v", r)
	}
	// Nothing of the upload is kept, not even the good files.
	if _, err := os.Stat(filepath.Join(music, "Mixed")); err == nil {
		t.Fatal("the folder was created")
	}
	if left := tree(t, filepath.Join(data, "uploads")); len(left) != 0 {
		t.Fatalf("leftovers: %v", left)
	}
}

func TestUploadRefusedWhenStorageIsNearlyFull(t *testing.T) {
	data, music := setup(t)
	// Asks to keep more space free than any disk has.
	b := start(t, data, music, "-min-free-mb", "1000000000")
	r := b.upload(t, "Big", upFile{"a.flac", song(t)})
	if r.Status != http.StatusInsufficientStorage || r.Error != "storage_full" {
		t.Fatalf("expected the refusal for full storage: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(music, "Big")); err == nil {
		t.Fatal("the folder was created")
	}
	// A box with room takes the same upload.
	data2, music2 := setup(t)
	b2 := start(t, data2, music2, "-min-free-mb", "1")
	if r := b2.upload(t, "Big", upFile{"a.flac", song(t)}); r.Status != 200 {
		t.Fatalf("upload with room: %+v", r)
	}
}

func TestUploadRefusedWhenItGrowsBeyondTheFreeSpaceWithoutAKnownSize(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music, "-min-free-mb", "1000000000")
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() { pw.CloseWithError(writeForm(mw, "Big", []upFile{{"a.flac", song(t)}})) }()
	resp, err := http.Post(b.base+"/api/upload", mw.FormDataContentType(), pr) // chunked: no length
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusInsufficientStorage {
		t.Fatalf("status %s", resp.Status)
	}
	if left := tree(t, filepath.Join(data, "uploads")); len(left) != 0 {
		t.Fatalf("leftovers: %v", left)
	}
}

// slowUpload is an upload whose body the test finishes by hand.
type slowUpload struct {
	pw   *io.PipeWriter
	mw   *multipart.Writer
	w    io.Writer
	rest []byte
	done chan upResult
}

// startSlowUpload sends the first half of a song and returns once the box is
// receiving it.
func startSlowUpload(t *testing.T, b *box, data, folder, name string) *slowUpload {
	t.Helper()
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	u := &slowUpload{pw: pw, mw: mw, done: make(chan upResult, 1)}
	go func() {
		resp, err := http.Post(b.base+"/api/upload", mw.FormDataContentType(), pr)
		r := upResult{}
		if err == nil {
			r.Status = resp.StatusCode
			resp.Body.Close()
		}
		u.done <- r
	}()
	s := song(t)
	if err := mw.WriteField("folder", folder); err != nil {
		t.Fatal(err)
	}
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="files"; filename="`+name+`"`)
	var err error
	if u.w, err = mw.CreatePart(h); err != nil {
		t.Fatal(err)
	}
	half := len(s) / 2
	if _, err := u.w.Write(s[:half]); err != nil {
		t.Fatal(err)
	}
	u.rest = s[half:]
	deadline := time.Now().Add(10 * time.Second)
	for len(tree(t, filepath.Join(data, "uploads"))) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the upload never started")
		}
		time.Sleep(20 * time.Millisecond)
	}
	return u
}

// finish sends the rest and returns the answer.
func (u *slowUpload) finish(t *testing.T) upResult {
	t.Helper()
	if _, err := u.w.Write(u.rest); err != nil {
		t.Fatal(err)
	}
	u.mw.Close()
	u.pw.Close()
	return <-u.done
}

// waitForNoUpload waits until the box has cleared its temporary folder.
func waitForNoUpload(t *testing.T, data string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for len(tree(t, filepath.Join(data, "uploads"))) != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("leftovers: %v", tree(t, filepath.Join(data, "uploads")))
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestInterruptedUploadLeavesNothing(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	u := startSlowUpload(t, b, data, "Half", "a.flac")
	u.pw.CloseWithError(io.ErrUnexpectedEOF) // the phone lost the connection
	<-u.done
	waitForNoUpload(t, data)
	if _, err := os.Stat(filepath.Join(music, "Half")); err == nil {
		t.Fatalf("the music folder has the half upload: %v", tree(t, music))
	}
}

func TestLeftoversOfAPowerCutAreCleanedUpAtStart(t *testing.T) {
	data, music := setup(t)
	stale := filepath.Join(data, "uploads", "up-123")
	if err := os.MkdirAll(stale, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stale, "half.flac"), []byte("half"), 0o644); err != nil {
		t.Fatal(err)
	}
	b := start(t, data, music)
	b.browse(t, "") // the program is up
	if left := tree(t, filepath.Join(data, "uploads")); len(left) != 0 {
		t.Fatalf("leftovers: %v", left)
	}
}

func TestUploadNamesCannotLeadOutsideTheMusicFolder(t *testing.T) {
	data, music := setup(t)
	// The music folder sits in a folder of its own so that an escape is visible.
	b := start(t, data, music)
	s := song(t)
	cases := []struct{ folder, name string }{
		{"../Escaped", "a.flac"},
		{"Story/../../Escaped", "a.flac"},
		{"/tmp/Escaped", "a.flac"},
		{"Fine", "../a.flac"},
		{"Fine", "../../Escaped/a.flac"},
		{"Fine", "/tmp/a.flac"},
		{"Fine", "x/../../a.flac"},
		{"Fine", `..\a.flac`},
		{"Fine", ".hidden.flac"},
		{"", ".."},
	}
	for _, c := range cases {
		r := b.upload(t, c.folder, upFile{c.name, s})
		if r.Status != http.StatusBadRequest {
			t.Errorf("folder %q, file %q: status %d, want 400", c.folder, c.name, r.Status)
		}
	}
	for _, p := range []string{filepath.Join(filepath.Dir(music), "Escaped"), filepath.Join(filepath.Dir(music), "a.flac"), "/tmp/Escaped", "/tmp/a.flac"} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("%s exists", p)
		}
	}
	for _, f := range tree(t, music) {
		if !strings.HasPrefix(f, "Story") && !strings.HasPrefix(f, "Other") {
			t.Errorf("unexpected file in the music: %s", f)
		}
	}
}

func TestRunningUploadPreventsTheIdleShutdown(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	u := startSlowUpload(t, b, data, "Slow", "a.flac")
	advance(b, "2h")
	notPoweredOff(t, b, data)
	if r := u.finish(t); r.Status != 200 {
		t.Fatalf("upload: %+v", r)
	}
	// Idle time counts from the end of the upload.
	advance(b, "29m")
	notPoweredOff(t, b, data)
	advance(b, "1m")
	waitFor(t, ev, "power off", func(s state) bool { return s.PowerOff })
}

func TestUploadingDoesNotInterruptPlayback(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, storyCard)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	before := playing(t, b, ev)
	for _, name := range []string{"a.flac", "b.flac", "c.flac"} {
		if r := b.upload(t, "More", upFile{name, song(t)}); r.Status != 200 {
			t.Fatalf("upload: %+v", r)
		}
	}
	notPoweredOff(t, b, data) // reads a fresh state
	st := next(t, b.events())
	if st.Playback != "play" || st.Song == nil || before.Song == nil || st.Song.File != before.Song.File {
		t.Fatalf("playback changed: before %+v, after %+v", before.Song, st)
	}
	if !b.browse(t, "More").hasSong("More/a.flac") {
		t.Fatal("the upload didn't appear")
	}
}

func TestUploadCannotFollowALinkOutOfTheMusicFolder(t *testing.T) {
	data, music := setup(t)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(music, "Link")); err != nil {
		t.Fatal(err)
	}
	b := start(t, data, music)
	s := song(t)
	for _, c := range []struct{ folder, name string }{{"Link", "a.flac"}, {"Link/New", "a.flac"}, {"", "Link/a.flac"}} {
		// The good file comes first: it must not stay behind either.
		r := b.upload(t, c.folder, upFile{"good.flac", s}, upFile{c.name, s})
		if r.Status != http.StatusBadRequest {
			t.Errorf("folder %q, file %q: status %d, want 400", c.folder, c.name, r.Status)
		}
	}
	if got := tree(t, outside); len(got) != 0 {
		t.Errorf("files outside the music folder: %v", got)
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Errorf("folders outside the music folder: %v", entries)
	}
	if _, err := os.Stat(filepath.Join(music, "good.flac")); err == nil {
		t.Error("a part of the refused upload stayed in the music")
	}
}

func TestUploadRefusesFilesThatExistAndNamesThem(t *testing.T) {
	data, music := setup(t)
	old, err := os.ReadFile(filepath.Join(music, "Story/01.flac"))
	if err != nil {
		t.Fatal(err)
	}
	b := start(t, data, music)
	r := b.upload(t, "Story", upFile{"new.flac", song(t)}, upFile{"01.flac", []byte("other")})
	if r.Status != http.StatusConflict || len(r.Files) != 1 || r.Files[0] != "Story/01.flac" {
		t.Fatalf("want 409 that names Story/01.flac: %+v", r)
	}
	if now, _ := os.ReadFile(filepath.Join(music, "Story/01.flac")); !bytes.Equal(now, old) {
		t.Error("the file in the music was overwritten")
	}
	if _, err := os.Stat(filepath.Join(music, "Story/new.flac")); err == nil {
		t.Error("a part of the refused upload was added")
	}
	if left := tree(t, filepath.Join(data, "uploads")); len(left) != 0 {
		t.Errorf("leftovers: %v", left)
	}
}
