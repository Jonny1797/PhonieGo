// Package e2e starts the whole program with a real MPD (silent output), a
// temporary data folder and small generated music files.
package e2e

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "phoniego-bin")
	if err != nil {
		panic(err)
	}
	binary = filepath.Join(dir, "phoniego")
	if out, err := exec.Command("go", "build", "-o", binary, "../cmd/phoniego").CombinedOutput(); err != nil {
		panic(string(out))
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type state struct {
	Playback     string `json:"playback"`
	Card         string `json:"card"`
	CardOnReader string `json:"card_on_reader"`
	Song         *struct {
		File string `json:"file"`
	} `json:"song"`
}

type box struct {
	t    *testing.T
	base string
	cmd  *exec.Cmd
}

// start runs the program and waits until its web server is up.
func start(t *testing.T, data, music string) *box {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, binary, "-data", data, "-music", music, "-listen", "127.0.0.1:0")
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(out)
	if !sc.Scan() {
		t.Fatal("program printed nothing")
	}
	fields := strings.Fields(sc.Text()) // listening on http://ADDR ...
	b := &box{t: t, base: fields[2], cmd: cmd}
	t.Cleanup(func() { b.stop(); cancel() })
	return b
}

func (b *box) stop() {
	if b.cmd.ProcessState == nil {
		b.cmd.Process.Signal(os.Interrupt)
		b.cmd.Wait()
	}
}

func (b *box) post(path string, kv ...string) {
	b.t.Helper()
	v := url.Values{}
	for i := 0; i < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	resp, err := http.PostForm(b.base+path, v)
	if err != nil {
		b.t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		b.t.Fatalf("POST %s: %s", path, resp.Status)
	}
}

// events connects to the SSE stream and delivers every pushed state.
func (b *box) events() <-chan state {
	b.t.Helper()
	resp, err := http.Get(b.base + "/api/events")
	if err != nil {
		b.t.Fatal(err)
	}
	b.t.Cleanup(func() { resp.Body.Close() })
	ch := make(chan state, 100)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if d, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				var s state
				if json.Unmarshal([]byte(d), &s) == nil {
					ch <- s
				}
			}
		}
	}()
	return ch
}

func waitFor(t *testing.T, ch <-chan state, what string, pred func(state) bool) state {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case s := <-ch:
			if pred(s) {
				return s
			}
		case <-timeout:
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// makeMusic generates a short FLAC file.
func makeMusic(t *testing.T, music, rel string) {
	t.Helper()
	p := filepath.Join(music, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=20", p).CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg: %v\n%s", err, out)
	}
}

func setup(t *testing.T) (data, music string) {
	data, music = t.TempDir(), t.TempDir()
	makeMusic(t, music, "Story/01.flac")
	makeMusic(t, music, "Other/01.flac")
	return
}

func writeCards(t *testing.T, data, json string) {
	if err := os.WriteFile(filepath.Join(data, "cards.json"), []byte(json), 0o644); err != nil {
		t.Fatal(err)
	}
}

const storyCard = `{"version":1,"cards":{"04A1":{"name":"Story","music":{"type":"folder","path":"Story"}}}}`

func TestPlacingRegisteredCardPlaysItsFolder(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, storyCard)
	b := start(t, data, music)
	ev := b.events()

	first := <-ev
	if first.Playback != "stop" {
		t.Fatalf("full state on connecting: want stop, got %+v", first)
	}
	b.post("/dev/place", "id", "04A1")
	s := waitFor(t, ev, "playing Story", func(s state) bool { return s.Playback == "play" })
	if s.Card != "04A1" || s.Song == nil || s.Song.File != "Story/01.flac" {
		t.Fatalf("unexpected state %+v", s)
	}
	if s.CardOnReader != "04A1" {
		t.Fatalf("card should be on the reader: %+v", s)
	}
}

func TestSecondClientGetsFullStateFirst(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, storyCard)
	b := start(t, data, music)
	b.post("/dev/place", "id", "04A1")
	waitFor(t, b.events(), "playing", func(s state) bool { return s.Playback == "play" })

	late := b.events()
	s := <-late
	if s.Playback != "play" || s.Card != "04A1" {
		t.Fatalf("late client's first message should be the full state, got %+v", s)
	}
}

func TestUnknownCardLeavesMusicAlone(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, storyCard)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "04A1")
	waitFor(t, ev, "playing", func(s state) bool { return s.Playback == "play" })
	b.post("/dev/place", "id", "FFFF")
	s := waitFor(t, ev, "unknown card on reader", func(s state) bool { return s.CardOnReader == "FFFF" })
	if s.Playback != "play" || s.Card != "04A1" {
		t.Fatalf("music should continue: %+v", s)
	}
}

func TestRegisteredCardSurvivesRestart(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	b.post("/dev/register", "id", "0B2", "folder", "Other")
	b.stop()

	b = start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "0B2")
	s := waitFor(t, ev, "playing Other", func(s state) bool { return s.Playback == "play" })
	if s.Song.File != "Other/01.flac" {
		t.Fatalf("unexpected %+v", s)
	}
}

func TestInterruptedSaveLeavesCardsFileIntact(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, storyCard)
	// A crash during a save leaves a half-written temporary file next to the real one.
	if err := os.WriteFile(filepath.Join(data, "cards.json.tmp"), []byte(`{"version":1,"car`), 0o644); err != nil {
		t.Fatal(err)
	}
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "04A1")
	waitFor(t, ev, "playing", func(s state) bool { return s.Playback == "play" })

	// A later save replaces the file completely and leaves no temporary file.
	b.post("/dev/register", "id", "0B2", "folder", "Other")
	raw, err := os.ReadFile(filepath.Join(data, "cards.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Version int
		Cards   map[string]any
	}
	if err := json.Unmarshal(raw, &f); err != nil || f.Version != 1 || len(f.Cards) != 2 {
		t.Fatalf("cards file not a complete document: %v %s", err, raw)
	}
	if _, err := os.Stat(filepath.Join(data, "cards.json.tmp")); err == nil {
		t.Fatal("temporary file left behind")
	}
}

func TestMPDOnlyReachableThroughLocalSocket(t *testing.T) {
	if c, err := net.DialTimeout("tcp", "127.0.0.1:6600", time.Second); err == nil {
		c.Close()
		t.Skip("something else already listens on MPD's default port")
	}
	data, music := setup(t)
	start(t, data, music)
	if fi, err := os.Stat(filepath.Join(data, "mpd.sock")); err != nil || fi.Mode()&os.ModeSocket == 0 {
		t.Fatalf("MPD socket missing: %v", err)
	}
	if c, err := net.DialTimeout("tcp", "127.0.0.1:6600", time.Second); err == nil {
		c.Close()
		t.Fatal("MPD answers on TCP port 6600")
	}
}
