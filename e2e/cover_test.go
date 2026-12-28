package e2e

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// makeImage writes a 64x64 picture of one colour; the format follows the extension.
func makeImage(t *testing.T, path, colour string) []byte {
	t.Helper()
	out, err := exec.Command("ffmpeg", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "color=c="+colour+":s=64x64",
		"-frames:v", "1", path).CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg: %v\n%s", err, out)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// makeSongWithCover writes a song that carries the picture inside.
func makeSongWithCover(t *testing.T, music, rel string, picture string) {
	t.Helper()
	p := filepath.Join(music, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=20",
		"-i", picture, "-map", "0", "-map", "1", "-c:a", "flac", "-c:v", "copy", "-disposition:v", "attached_pic", p).CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg: %v\n%s", err, out)
	}
}

func (b *box) get(path string, header ...string) (*http.Response, []byte) {
	b.t.Helper()
	req, _ := http.NewRequest("GET", b.base+path, nil)
	for i := 0; i < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp, body
}

func coverURL(file string) string { return "/api/cover?file=" + url.QueryEscape(file) }

func TestCoverFromAFolderImage(t *testing.T) {
	data, music := setup(t)
	img := makeImage(t, filepath.Join(music, "Story", "cover.jpg"), "red")
	b := start(t, data, music)
	resp, body := b.get(coverURL("Story/01.flac"))
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/jpeg" || !bytes.Equal(body, img) {
		t.Fatalf("%s %q, %d bytes, want the %d bytes of cover.jpg", resp.Status, resp.Header.Get("Content-Type"), len(body), len(img))
	}
}

func TestCoverFromTheSongFile(t *testing.T) {
	data, music := setup(t)
	pic := filepath.Join(t.TempDir(), "pic.png")
	img := makeImage(t, pic, "blue")
	makeSongWithCover(t, music, "Story/03.flac", pic)
	b := start(t, data, music)
	resp, body := b.get(coverURL("Story/03.flac"))
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/png" || len(body) == 0 {
		t.Fatalf("%s %q, %d bytes", resp.Status, resp.Header.Get("Content-Type"), len(body))
	}
	// The picture inside the song comes before the folder.
	if len(body) < 8 || string(body[1:4]) != "PNG" {
		t.Fatalf("not a PNG: % x", body[:8])
	}
	_ = img
}

func TestSongWithoutACoverHasNone(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	resp, _ := b.get(coverURL("Story/01.flac"))
	if resp.StatusCode != 404 {
		t.Fatalf("%s", resp.Status)
	}
	resp, _ = b.get(coverURL("Story/missing.flac"))
	if resp.StatusCode != 404 {
		t.Fatalf("missing song: %s", resp.Status)
	}
}

func TestUnchangedCoverIsNotSentAgain(t *testing.T) {
	data, music := setup(t)
	makeImage(t, filepath.Join(music, "Story", "cover.jpg"), "green")
	b := start(t, data, music)
	resp, _ := b.get(coverURL("Story/01.flac"))
	tag := resp.Header.Get("ETag")
	if tag == "" {
		t.Fatal("no ETag")
	}
	resp, body := b.get(coverURL("Story/01.flac"), "If-None-Match", tag)
	if resp.StatusCode != 304 || len(body) != 0 {
		t.Fatalf("%s with %d bytes", resp.Status, len(body))
	}
	// A new picture is sent.
	makeImage(t, filepath.Join(music, "Story", "cover.jpg"), "yellow")
	resp, body = b.get(coverURL("Story/01.flac"), "If-None-Match", tag)
	if resp.StatusCode != 200 || len(body) == 0 {
		t.Fatalf("changed cover: %s", resp.Status)
	}
}

func TestLoadingCoversDoesNotInterruptPlayback(t *testing.T) {
	data, music := setup(t)
	makeImage(t, filepath.Join(music, "Story", "cover.jpg"), "red")
	writeCards(t, data, storyCard)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "04A1")
	waitFor(t, ev, "playing", func(s state) bool { return s.Playback == "play" })
	for i := 0; i < 20; i++ {
		if resp, _ := b.get(coverURL("Story/01.flac")); resp.StatusCode != 200 {
			t.Fatal(resp.Status)
		}
	}
	s := next(t, b.events())
	if s.Playback != "play" || s.Song == nil || s.Song.File != "Story/01.flac" {
		t.Fatalf("%+v", s)
	}
}
