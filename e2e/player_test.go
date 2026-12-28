package e2e

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// playStory plays the folder Story, which has two songs of 20 s.
func playStory(t *testing.T) (*box, <-chan state, string) {
	t.Helper()
	data, music := setup(t)
	makeMusic(t, music, "Story/02.flac")
	writeCards(t, data, storyCard)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "04A1")
	waitFor(t, ev, "playing", func(s state) bool { return s.Playback == "play" })
	return b, ev, data
}

func TestStateShowsTheQueueTheDurationAndTheMaximumVolume(t *testing.T) {
	b, _, _ := playStory(t)
	s := next(t, b.events())
	if len(s.Queue) != 2 || s.Queue[0].File != "Story/01.flac" || s.Queue[1].File != "Story/02.flac" {
		t.Fatalf("queue: %+v", s.Queue)
	}
	if s.SongIndex != 0 || s.Duration < 19 || s.Duration > 21 {
		t.Fatalf("song index %d, duration %v", s.SongIndex, s.Duration)
	}
	if s.MaxVolume != 80 {
		t.Fatalf("max volume %d, settings say 80", s.MaxVolume)
	}
}

func TestSeekMovesTheElapsedTime(t *testing.T) {
	b, ev, _ := playStory(t)
	b.post("/api/seek", "value", "12")
	s := waitFor(t, ev, "elapsed 12 s", func(s state) bool { return s.Elapsed >= 12 })
	if s.Elapsed > 14 || s.Playback != "play" {
		t.Fatalf("after seeking to 12 s: %+v", s)
	}
}

func TestSeekBeyondTheSongIsRefused(t *testing.T) {
	b, _, _ := playStory(t)
	for _, v := range []string{"-1", "500", "x"} {
		resp, err := http.PostForm(b.base+"/api/seek", url.Values{"value": {v}})
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 400 {
			t.Fatalf("seek %s: %s", v, resp.Status)
		}
	}
}

func TestPlayingASongOfTheQueueJumpsToIt(t *testing.T) {
	b, ev, _ := playStory(t)
	b.post("/api/play-song", "index", "1")
	s := waitFor(t, ev, "second song", func(s state) bool { return s.SongIndex == 1 })
	if s.Song.File != "Story/02.flac" || s.Playback != "play" || len(s.Queue) != 2 {
		t.Fatalf("%+v", s)
	}
}

func TestElapsedTimeDoesNotFloodTheClients(t *testing.T) {
	_, ev, _ := playStory(t)
	time.Sleep(200 * time.Millisecond)
	for len(ev) > 0 {
		<-ev
	}
	time.Sleep(2 * time.Second)
	if n := len(ev); n > 1 {
		t.Fatalf("%d states in 2 s of plain playing", n)
	}
}

func TestRequestsFromOtherWebsitesAreRefused(t *testing.T) {
	b, _, data := playStory(t)
	try := func(origin string) int {
		req, _ := http.NewRequest("POST", b.base+"/api/command", strings.NewReader("name=play_pause"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	for _, origin := range []string{"https://evil.example", "null"} {
		if c := try(origin); c != 403 {
			t.Fatalf("origin %s: %d", origin, c)
		}
	}
	if st := mpdStatus(t, data); st["state"] != "play" {
		t.Fatalf("a refused request paused the music: %v", st)
	}
	if c := try(b.base); c != 200 {
		t.Fatalf("the page's own origin: %d", c)
	}
	if st := mpdStatus(t, data); st["state"] != "pause" {
		t.Fatalf("the page's own request did nothing: %v", st)
	}
}

func TestThePageIsServed(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	resp, err := http.Get(b.base + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var sb strings.Builder
	buf := make([]byte, 4096)
	for n, _ := resp.Body.Read(buf); n > 0; n, _ = resp.Body.Read(buf) {
		sb.Write(buf[:n])
	}
	if resp.StatusCode != 200 || !strings.Contains(sb.String(), `id="app"`) {
		t.Fatalf("%s: %.200s", resp.Status, sb.String())
	}
}
