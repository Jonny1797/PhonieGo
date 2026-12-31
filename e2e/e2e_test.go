// Package e2e starts the whole program with a real MPD (silent output), a
// temporary data folder and small generated music files.
package e2e

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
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

// TestMain builds the program, or uses the one named by PHONIEGO_BIN.
func TestMain(m *testing.M) {
	if binary = os.Getenv("PHONIEGO_BIN"); binary != "" {
		os.Exit(m.Run())
	}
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
	Playback            string `json:"playback"`
	Card                string `json:"card"`
	CardOnReader        string `json:"card_on_reader"`
	BrokenCard          string `json:"broken_card"`
	UnknownCard         string `json:"unknown_card"`
	CardMode            string `json:"card_mode"`
	StartupVolume       int    `json:"startup_volume"`
	StartupSound        bool   `json:"startup_sound"`
	Language            string `json:"language"`
	IdleShutdownMinutes int    `json:"idle_shutdown_minutes"`
	Volume              int    `json:"volume"`
	Muted               bool   `json:"muted"`
	Shuffled            bool   `json:"shuffled"`
	Repeat              string `json:"repeat"`
	SleepTimer          *struct {
		Left float64 `json:"left"`
	} `json:"sleep_timer"`
	MaxVolume    int  `json:"max_volume"`
	Starting     bool `json:"starting"`
	ShuttingDown bool `json:"shutting_down"`
	PowerOff     bool `json:"power_off"`
	Scanning     bool `json:"scanning"`
	CardsVersion int  `json:"cards_version"`
	PinSet       bool `json:"pin_set"`
	Assign       *struct {
		Status  string    `json:"status"`
		Card    string    `json:"card"`
		Current *cardInfo `json:"current"`
	} `json:"assign"`
	Checking *struct {
		Card string    `json:"card"`
		Info *cardInfo `json:"info"`
	} `json:"checking"`

	Update *struct {
		Available bool       `json:"available"`
		Version   string     `json:"version"`
		Previous  string     `json:"previous"`
		Operation *updateRun `json:"operation"`
		Result    *updateRun `json:"result"`
	} `json:"update"`

	Wifi *struct {
		Manageable bool   `json:"manageable"`
		Connection string `json:"connection"`
		Network    string `json:"network"`
		Hotspot    struct {
			Available   bool `json:"available"`
			Enabled     bool `json:"enabled"`
			PasswordSet bool `json:"password_set"`
		} `json:"hotspot"`
		Join *struct {
			Network string `json:"network"`
			Status  string `json:"status"`
			Error   string `json:"error"`
		} `json:"join"`
	} `json:"wifi"`

	SettingsError string `json:"settings_error"`
	// SettingsIgnored is nil when the settings file had nothing unknown.
	SettingsIgnored *struct {
		Fields []struct {
			Button      string `json:"button"`
			Combination string `json:"combination"`
			Name        string `json:"name"`
		} `json:"fields"`
		Commands []struct {
			Button      string `json:"button"`
			Combination string `json:"combination"`
			Press       string `json:"press"`
			Command     string `json:"command"`
		} `json:"commands"`
	} `json:"settings_ignored"`
	Song *struct {
		File string `json:"file"`
	} `json:"song"`
	Elapsed   float64 `json:"elapsed"`
	Duration  float64 `json:"duration"`
	SongIndex int     `json:"song_index"`
	Queue     []struct {
		File     string  `json:"file"`
		Title    string  `json:"title"`
		Duration float64 `json:"duration"`
	} `json:"queue"`
}

// updateRun is a running or finished update or going back.
type updateRun struct {
	Operation string `json:"operation"`
	From      string `json:"from"`
	To        string `json:"to"`
	Phase     string `json:"phase"`
	Result    string `json:"result"`
}

type box struct {
	t    *testing.T
	base string
	cmd  *exec.Cmd
}

// start runs the program and waits until its web server is up.
func start(t *testing.T, data, music string, flags ...string) *box {
	t.Helper()
	return startProgram(t, binary, data, music, flags...)
}

// startProgram is start for a program somewhere else, such as an installed one.
func startProgram(t *testing.T, exe, data, music string, flags ...string) *box {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	args := append([]string{"-data", data, "-music", music, "-listen", "127.0.0.1:0"}, flags...)
	cmd := exec.CommandContext(ctx, exe, args...)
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

// next returns the next pushed state.
func next(t *testing.T, ch <-chan state) state {
	t.Helper()
	return waitFor(t, ch, "a state", func(state) bool { return true })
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
	// Most tests don't want the startup sound in the way.
	writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":80,"startup_sound":false}`)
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

	first := next(t, ev)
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
	s := next(t, late)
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

func TestOldMusicDoesNotStartByItselfAfterAPowerCut(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	b.post("/dev/register", "id", "S", "folder", "Story")
	b.post("/dev/place", "id", "S") // plays once the library scan is saved
	waitFor(t, b.events(), "playing", func(s state) bool { return s.Playback == "play" })
	b.stop()
	// What MPD saves every 2 minutes while music plays, and restores at its start.
	saved := "sw_volume: 30\nstate: play\ncurrent: 0\ntime: 5.000000\nplaylist_begin\n0:Story/01.flac\nplaylist_end\n"
	if err := os.WriteFile(filepath.Join(data, "mpd", "state"), []byte(saved), 0o644); err != nil {
		t.Fatal(err)
	}

	b = start(t, data, music)
	next(t, b.events())
	if st := mpdStatus(t, data); st["state"] != "stop" || st["playlistlength"] != "0" {
		t.Fatalf("old music plays without a card: %v", st)
	}
}

func TestStaleTemporaryFileIsIgnored(t *testing.T) {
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

	b.post("/dev/register", "id", "0B2", "folder", "Other")
	if n, err := countCards(data); err != nil || n != 2 {
		t.Fatalf("want 2 cards, got %d: %v", n, err)
	}
	if _, err := os.Stat(filepath.Join(data, "cards.json.tmp")); err == nil {
		t.Fatal("temporary file left behind")
	}
}

// A crash leaves the cards file as it is at that moment, so the file has to be
// complete at every moment while the program saves.
func TestCardsFileIsCompleteAtEveryMomentOfASave(t *testing.T) {
	data, music := t.TempDir(), t.TempDir()
	// Many cards make each save long enough to be caught in the middle.
	const initial, saves = 5000, 30
	var cards []string
	for i := range initial {
		cards = append(cards, fmt.Sprintf(`"C%d":{"music":{"type":"folder","path":"Story"}}`, i))
	}
	writeCards(t, data, `{"version":1,"cards":{`+strings.Join(cards, ",")+`}}`)
	// A second name for the old file shows whether a save writes into it.
	old := t.TempDir()
	if err := os.Link(filepath.Join(data, "cards.json"), filepath.Join(old, "cards.json")); err != nil {
		t.Fatal(err)
	}
	b := start(t, data, music)

	stop, result := make(chan struct{}), make(chan error, 1)
	go func() {
		for {
			if n, err := countCards(data); err != nil || n < initial {
				result <- fmt.Errorf("incomplete cards file with %d cards: %v", n, err)
				return
			}
			select {
			case <-stop:
				result <- nil
				return
			default:
			}
		}
	}()
	for i := range saves {
		b.post("/dev/register", "id", fmt.Sprintf("NEW%d", i), "folder", "Other")
	}
	close(stop)
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if n, err := countCards(old); err != nil || n != initial {
		t.Fatalf("a save wrote into the old file: want %d cards, got %d: %v", initial, n, err)
	}
	if n, err := countCards(data); err != nil || n != initial+saves {
		t.Fatalf("want %d cards, got %d: %v", initial+saves, n, err)
	}
}

// countCards reads the cards file like a program starting right now would.
func countCards(data string) (int, error) {
	raw, err := os.ReadFile(filepath.Join(data, "cards.json"))
	if err != nil {
		return 0, err
	}
	var f struct {
		Version int
		Cards   map[string]any
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return 0, err
	}
	if f.Version != 1 {
		return 0, fmt.Errorf("version %d", f.Version)
	}
	return len(f.Cards), nil
}

func TestBoxReactsWhileLibraryScanRuns(t *testing.T) {
	data, music := setup(t)
	// Enough files to keep MPD's first scan busy for a while.
	for i := range 5000 {
		if err := os.Link(filepath.Join(music, "Other/01.flac"), filepath.Join(music, "Other", fmt.Sprintf("x%d.flac", i))); err != nil {
			t.Fatal(err)
		}
	}
	writeCards(t, data, storyCard)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "04A1")
	b.post("/dev/place", "id", "FFFF")
	s := waitFor(t, ev, "second card on reader", func(s state) bool { return s.CardOnReader == "FFFF" })
	if s.Playback != "stop" {
		t.Fatalf("box reacted only after the scan: %+v", s)
	}
	s = waitFor(t, ev, "playing after the scan", func(s state) bool { return s.Playback == "play" })
	if s.Card != "04A1" || s.Song == nil || s.Song.File != "Story/01.flac" {
		t.Fatalf("unexpected state %+v", s)
	}
}

func TestPathsWithQuotes(t *testing.T) {
	root := t.TempDir()
	data, music := filepath.Join(root, `d"a\b`), filepath.Join(root, `m"u\s`)
	makeMusic(t, music, "Story/01.flac")
	if err := os.Mkdir(data, 0o755); err != nil {
		t.Fatal(err)
	}
	writeCards(t, data, storyCard)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "04A1")
	waitFor(t, ev, "playing", func(s state) bool { return s.Playback == "play" })
}

func TestRegisterNeedsCardAndFolder(t *testing.T) {
	data, music := t.TempDir(), t.TempDir()
	b := start(t, data, music)
	for _, v := range []url.Values{{"folder": {"Story"}}, {"id": {"04A1"}}} {
		resp, err := http.PostForm(b.base+"/dev/register", v)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("register with %v: want 400, got %s", v, resp.Status)
		}
	}
}

// Linux only: looks up MPD's open sockets in /proc.
func TestMPDOnlyReachableThroughLocalSocket(t *testing.T) {
	data, music := t.TempDir(), t.TempDir()
	b := start(t, data, music)
	if fi, err := os.Stat(filepath.Join(data, "mpd.sock")); err != nil || fi.Mode()&os.ModeSocket == 0 {
		t.Fatalf("MPD socket missing: %v", err)
	}
	proc := fmt.Sprintf("/proc/%d", b.cmd.Process.Pid)
	if len(listeningTCP(t, proc)) == 0 {
		t.Fatal("the check doesn't even find the web server's port")
	}
	lists, _ := filepath.Glob(proc + "/task/*/children")
	var children []string
	for _, l := range lists {
		raw, err := os.ReadFile(l)
		if err != nil {
			t.Fatal(err)
		}
		children = append(children, strings.Fields(string(raw))...)
	}
	if len(children) != 1 {
		t.Fatalf("want MPD as the only child process, got %v", children)
	}
	if l := listeningTCP(t, "/proc/"+children[0]); len(l) > 0 {
		t.Fatalf("MPD listens on TCP: %v", l)
	}
}

// listeningTCP returns the local addresses (in hex) a process listens on.
func listeningTCP(t *testing.T, proc string) []string {
	t.Helper()
	fds, err := os.ReadDir(proc + "/fd")
	if err != nil {
		t.Fatal(err)
	}
	open := map[string]bool{}
	for _, fd := range fds {
		if l, err := os.Readlink(proc + "/fd/" + fd.Name()); err == nil {
			open[l] = true
		}
	}
	var found []string
	for _, table := range []string{"/net/tcp", "/net/tcp6"} {
		raw, err := os.ReadFile(proc + table)
		if os.IsNotExist(err) {
			continue // no IPv6
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(raw), "\n") {
			f := strings.Fields(line)
			if len(f) > 9 && f[3] == "0A" && open["socket:["+f[9]+"]"] { // 0A: listening
				found = append(found, f[1])
			}
		}
	}
	return found
}
