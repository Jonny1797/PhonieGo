package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// makeTagged generates a one second song whose format follows the extension.
// tags are ffmpeg metadata such as "album=Name".
func makeTagged(t *testing.T, music, rel string, tags ...string) {
	t.Helper()
	p := filepath.Join(music, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	args := []string{"-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=1"}
	for _, tag := range tags {
		args = append(args, "-metadata", tag)
	}
	out, err := exec.Command("ffmpeg", append(args, p)...).CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg %s: %v\n%s", rel, err, out)
	}
}

func (b *box) getJSON(path string, v any) {
	b.t.Helper()
	resp, err := http.Get(b.base + path)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b.t.Fatalf("GET %s: %s", path, resp.Status)
	}
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		b.t.Fatalf("GET %s: %v", path, err)
	}
}

// queue returns the files of the play queue in order.
func (b *box) queue() []string {
	b.t.Helper()
	var songs []struct {
		File string `json:"file"`
	}
	b.getJSON("/dev/queue", &songs)
	files := []string{}
	for _, s := range songs {
		files = append(files, s.File)
	}
	return files
}

// playCard registers the card and waits until the box plays it.
func playCard(t *testing.T, b *box, id string, kv ...string) {
	t.Helper()
	ev := b.events()
	b.post("/dev/register", append([]string{"id", id}, kv...)...)
	b.post("/dev/place", "id", id)
	waitFor(t, ev, "playing "+id, func(s state) bool { return s.Playback == "play" && s.Card == id })
}

func checkQueue(t *testing.T, b *box, want ...string) {
	t.Helper()
	if got := b.queue(); !reflect.DeepEqual(got, want) {
		t.Fatalf("queue:\n got %q\nwant %q", got, want)
	}
}

func TestFolderPlaysSubfoldersInNaturalOrder(t *testing.T) {
	data, music := t.TempDir(), t.TempDir()
	for _, f := range []string{"Book/10.flac", "Book/2.flac", "Book/1.flac", "Book/Extra/1.flac", "Other/1.flac"} {
		makeTagged(t, music, f)
	}
	b := start(t, data, music)
	playCard(t, b, "A", "folder", "Book")
	checkQueue(t, b, "Book/1.flac", "Book/2.flac", "Book/10.flac", "Book/Extra/1.flac")
}

func TestAudiobookWithSeveralCDFolders(t *testing.T) {
	data, music := t.TempDir(), t.TempDir()
	for _, f := range []string{"Book/CD 10/01.flac", "Book/CD 2/01.flac", "Book/CD 1/02.flac", "Book/CD 1/01.flac", "Book/CD 2/02.flac"} {
		makeTagged(t, music, f, "album=Book", "title=x")
	}
	b := start(t, data, music)
	playCard(t, b, "A", "folder", "Book")
	checkQueue(t, b, "Book/CD 1/01.flac", "Book/CD 1/02.flac", "Book/CD 2/01.flac", "Book/CD 2/02.flac", "Book/CD 10/01.flac")
}

func TestAlbumPlaysByDiscAndTrackAcrossFolders(t *testing.T) {
	data, music := t.TempDir(), t.TempDir()
	makeTagged(t, music, "x/a.flac", "album=Hits", "album_artist=Band", "disc=2", "track=1")
	makeTagged(t, music, "y/b.flac", "album=Hits", "album_artist=Band", "disc=1", "track=10")
	makeTagged(t, music, "x/c.flac", "album=Hits", "album_artist=Band", "disc=1", "track=2")
	makeTagged(t, music, "z/d.flac", "album=Hits", "album_artist=Other", "disc=1", "track=1")
	makeTagged(t, music, "z/e.flac", "album=Misc", "album_artist=Band", "track=1")
	b := start(t, data, music)
	playCard(t, b, "A", "type", "album", "album", "Hits", "album_artist", "Band")
	checkQueue(t, b, "x/c.flac", "y/b.flac", "x/a.flac")
}

func TestAlbumWithoutAlbumArtistMatchesByName(t *testing.T) {
	data, music := t.TempDir(), t.TempDir()
	makeTagged(t, music, "a.flac", "album=Solo", "track=2")
	makeTagged(t, music, "b.flac", "album=Solo", "track=1")
	makeTagged(t, music, "c.flac", "album=Else", "track=1")
	b := start(t, data, music)
	playCard(t, b, "A", "type", "album", "album", "Solo")
	checkQueue(t, b, "b.flac", "a.flac")
}

func TestAlbumWithoutAlbumArtistLeavesOutTaggedAlbums(t *testing.T) {
	data, music := t.TempDir(), t.TempDir()
	makeTagged(t, music, "a.flac", "album=Hits", "album_artist=Band", "track=1")
	makeTagged(t, music, "b.flac", "album=Hits", "album_artist=Other", "track=1")
	makeTagged(t, music, "c.flac", "album=Hits", "artist=Ann", "track=1")
	b := start(t, data, music)
	playCard(t, b, "A", "type", "album", "album", "Hits")
	checkQueue(t, b, "c.flac")
}

func TestSongCardPlaysThatSong(t *testing.T) {
	data, music := t.TempDir(), t.TempDir()
	makeTagged(t, music, "Dir/one.flac")
	makeTagged(t, music, "Dir/two.flac")
	b := start(t, data, music)
	playCard(t, b, "A", "type", "song", "song", "Dir/two.flac")
	checkQueue(t, b, "Dir/two.flac")
}

func TestCardWithMissingMusicIsBroken(t *testing.T) {
	data, music := t.TempDir(), t.TempDir()
	// Long enough to still play when the other card is placed.
	makeMusic(t, music, "Here/1.flac")
	b := start(t, data, music)
	playCard(t, b, "OK", "folder", "Here")
	ev := b.events()
	b.post("/dev/register", "id", "GONE", "folder", "Gone")
	b.post("/dev/place", "id", "GONE")
	s := waitFor(t, ev, "broken card", func(s state) bool { return s.BrokenCard == "GONE" })
	if s.Playback != "play" || s.Card != "OK" {
		t.Fatalf("the music that played should go on: %+v", s)
	}
	b.post("/dev/register", "id", "GONEALBUM", "type", "album", "album", "Nope")
	b.post("/dev/place", "id", "GONEALBUM")
	waitFor(t, ev, "broken album card", func(s state) bool { return s.BrokenCard == "GONEALBUM" })
	// A card that plays clears the report.
	b.post("/dev/place", "id", "OK")
	waitFor(t, ev, "report cleared", func(s state) bool { return s.BrokenCard == "" && s.Card == "OK" })
}

func TestBrokenCardDoesNotRunItsCommands(t *testing.T) {
	data, music := t.TempDir(), t.TempDir()
	// Long enough to still play when the other card is placed.
	makeMusic(t, music, "Here/1.flac")
	b := start(t, data, music)
	playCard(t, b, "OK", "folder", "Here")
	ev := b.events()
	b.post("/dev/register", "id", "GONE", "folder", "Gone", "commands", "play_pause")
	b.post("/dev/place", "id", "GONE")
	s := waitFor(t, ev, "broken card", func(s state) bool { return s.BrokenCard == "GONE" })
	if s.Playback != "play" || s.Card != "OK" {
		t.Fatalf("the music that played should go on: %+v", s)
	}
}

func TestEveryFormatPlays(t *testing.T) {
	data, music := t.TempDir(), t.TempDir()
	exts := []string{"mp3", "m4a", "flac", "ogg", "opus"}
	for _, e := range exts {
		makeTagged(t, music, "fmt/song."+e, "title=T")
	}
	b := start(t, data, music)
	playCard(t, b, "A", "folder", "fmt")
	var want []string
	for _, e := range []string{"flac", "m4a", "mp3", "ogg", "opus"} {
		want = append(want, "fmt/song."+e)
	}
	checkQueue(t, b, want...)
	for _, e := range exts {
		id := "S" + e
		playCard(t, b, id, "type", "song", "song", "fmt/song."+e)
		checkQueue(t, b, "fmt/song."+e)
	}
}

func TestLibraryAPI(t *testing.T) {
	data, music := t.TempDir(), t.TempDir()
	makeTagged(t, music, "Pop/b.flac", "title=Beta", "artist=Ann", "album=Hits", "album_artist=Band", "track=2", "disc=1")
	makeTagged(t, music, "Pop/a.flac", "title=Alpha", "artist=Ann", "album=Hits", "album_artist=Band", "track=1", "disc=1")
	makeTagged(t, music, "Pop/Live/c.flac", "title=Gamma", "album=Hits", "album_artist=Other", "track=1")
	makeTagged(t, music, "Plain/d.flac")
	b := start(t, data, music)

	var folders []struct {
		Path string `json:"path"`
	}
	b.getJSON("/api/library/folders", &folders)
	var paths []string
	for _, f := range folders {
		paths = append(paths, f.Path)
	}
	if want := []string{"Plain", "Pop", "Pop/Live"}; !reflect.DeepEqual(paths, want) {
		t.Fatalf("folders: got %q want %q", paths, want)
	}

	var albums []struct {
		Album       string `json:"album"`
		AlbumArtist string `json:"album_artist"`
		Songs       int    `json:"songs"`
	}
	b.getJSON("/api/library/albums", &albums)
	got := fmt.Sprint(albums)
	if want := "[{Hits Band 2} {Hits Other 1}]"; got != want {
		t.Fatalf("albums: got %s want %s", got, want)
	}

	type song struct {
		File        string  `json:"file"`
		Title       string  `json:"title"`
		Artist      string  `json:"artist"`
		Album       string  `json:"album"`
		AlbumArtist string  `json:"album_artist"`
		Track       int     `json:"track"`
		Disc        int     `json:"disc"`
		Duration    float64 `json:"duration"`
	}
	var songs []song
	b.getJSON("/api/library/songs?folder=Pop", &songs)
	if len(songs) != 3 || songs[0].File != "Pop/a.flac" || songs[2].File != "Pop/Live/c.flac" {
		t.Fatalf("songs of Pop: %+v", songs)
	}
	a := songs[0]
	if a.Title != "Alpha" || a.Artist != "Ann" || a.Album != "Hits" || a.AlbumArtist != "Band" || a.Track != 1 || a.Disc != 1 || a.Duration < 0.5 || a.Duration > 2 {
		t.Fatalf("metadata: %+v", a)
	}
	b.getJSON("/api/library/songs?album=Hits&album_artist=Band", &songs)
	if len(songs) != 2 || songs[0].Title != "Alpha" || songs[1].Title != "Beta" {
		t.Fatalf("songs of the album: %+v", songs)
	}
	if !strings.HasPrefix(songs[0].File, "Pop/") {
		t.Fatalf("file should be relative: %+v", songs[0])
	}
}
