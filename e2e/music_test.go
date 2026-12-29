package e2e

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

type browseResult struct {
	Folders []struct {
		Path string `json:"path"`
		Name string `json:"name"`
		File string `json:"file"`
	} `json:"folders"`
	Songs []struct {
		File string `json:"file"`
	} `json:"songs"`
}

type searchResult struct {
	Folders []struct {
		Path string `json:"path"`
		File string `json:"file"`
	} `json:"folders"`
	Albums []struct {
		Album       string `json:"album"`
		AlbumArtist string `json:"album_artist"`
		File        string `json:"file"`
	} `json:"albums"`
	Songs []struct {
		File  string `json:"file"`
		Title string `json:"title"`
	} `json:"songs"`
}

func (r searchResult) folderPaths() []string {
	out := []string{}
	for _, f := range r.Folders {
		out = append(out, f.Path)
	}
	return out
}

func (r searchResult) songFiles() []string {
	out := []string{}
	for _, s := range r.Songs {
		out = append(out, s.File)
	}
	return out
}

// quietBox makes empty data and music folders for a box without startup sound.
func quietBox(t *testing.T) (data, music string) {
	data, music = t.TempDir(), t.TempDir()
	writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":80,"startup_sound":false}`)
	return
}

func get(t *testing.T, b *box, path string, v any) {
	t.Helper()
	b.getJSON(path, v)
}

func TestBrowseListsSubfoldersAndSongsWithACoverSong(t *testing.T) {
	data, music := quietBox(t)
	makeTagged(t, music, "Kids/Story/2.flac")
	makeTagged(t, music, "Kids/Story/1.flac")
	makeTagged(t, music, "Kids/Songs/a.flac")
	makeTagged(t, music, "Kids/loose.flac")
	makeTagged(t, music, "Other/x.flac")
	b := start(t, data, music)

	var top browseResult
	get(t, b, "/api/library/browse", &top)
	if len(top.Folders) != 2 || top.Folders[0].Path != "Kids" || top.Folders[1].Path != "Other" || len(top.Songs) != 0 {
		t.Fatalf("top level: %+v", top)
	}
	if top.Folders[0].Name != "Kids" {
		t.Fatalf("name: %+v", top.Folders[0])
	}
	// A folder's cover comes from its first song in natural path order, subfolders included.
	if top.Folders[0].File != "Kids/loose.flac" {
		t.Fatalf("cover song of Kids: %q", top.Folders[0].File)
	}

	var kids browseResult
	get(t, b, "/api/library/browse?folder="+url.QueryEscape("Kids"), &kids)
	if len(kids.Folders) != 2 || kids.Folders[0].Path != "Kids/Songs" || kids.Folders[1].Path != "Kids/Story" || kids.Folders[1].Name != "Story" {
		t.Fatalf("Kids: %+v", kids.Folders)
	}
	if kids.Folders[1].File != "Kids/Story/1.flac" {
		t.Fatalf("cover song of Story: %q", kids.Folders[1].File)
	}
	if len(kids.Songs) != 1 || kids.Songs[0].File != "Kids/loose.flac" {
		t.Fatalf("songs directly in Kids: %+v", kids.Songs)
	}
}

func TestAlbumsHaveACoverSong(t *testing.T) {
	data, music := quietBox(t)
	makeTagged(t, music, "x/b.flac", "album=Hits", "album_artist=Band", "track=2")
	makeTagged(t, music, "y/a.flac", "album=Hits", "album_artist=Band", "track=1")
	b := start(t, data, music)
	var albums []struct {
		File string `json:"file"`
	}
	get(t, b, "/api/library/albums", &albums)
	if len(albums) != 1 || albums[0].File != "y/a.flac" {
		t.Fatalf("%+v", albums)
	}
}

func TestSearchFindsFoldersAlbumsAndSongs(t *testing.T) {
	data, music := quietBox(t)
	// A folder and an album with the same name, in different places.
	makeTagged(t, music, "Dino/1.flac", "title=Roar")
	makeTagged(t, music, "Mixed/a.flac", "title=Stomp", "album=Dino", "album_artist=Rex")
	makeTagged(t, music, "Mixed/b.flac", "title=Quiet", "album=Other", "artist=Dina")
	makeTagged(t, music, "Zoo/c.flac", "title=Big DINO song")
	makeTagged(t, music, "Zoo/d.flac", "title=Elephant")
	b := start(t, data, music)

	var r searchResult
	get(t, b, "/api/library/search?q=dino", &r)
	if want := []string{"Dino"}; !reflect.DeepEqual(r.folderPaths(), want) {
		t.Fatalf("folders: %q want %q", r.folderPaths(), want)
	}
	if len(r.Albums) != 1 || r.Albums[0].Album != "Dino" || r.Albums[0].AlbumArtist != "Rex" || r.Albums[0].File != "Mixed/a.flac" {
		t.Fatalf("albums: %+v", r.Albums)
	}
	// Songs match on title, album and folder, not on unrelated songs.
	if want := []string{"Dino/1.flac", "Mixed/a.flac", "Zoo/c.flac"}; !reflect.DeepEqual(r.songFiles(), want) {
		t.Fatalf("songs: %q want %q", r.songFiles(), want)
	}

	get(t, b, "/api/library/search?q=elephant", &r)
	if len(r.Folders) != 0 || len(r.Albums) != 0 || !reflect.DeepEqual(r.songFiles(), []string{"Zoo/d.flac"}) {
		t.Fatalf("elephant: %+v", r)
	}
	get(t, b, "/api/library/search?q=", &r)
	if len(r.Folders)+len(r.Albums)+len(r.Songs) != 0 {
		t.Fatalf("empty search should find nothing: %+v", r)
	}
}

func TestSearchStaysQuickWithARealisticLibrary(t *testing.T) {
	data, music := quietBox(t)
	makeTagged(t, music, "seed.flac", "title=Seed")
	seed, err := os.ReadFile(filepath.Join(music, "seed.flac"))
	if err != nil {
		t.Fatal(err)
	}
	for a := 0; a < 60; a++ {
		for s := 0; s < 20; s++ {
			dir := filepath.Join(music, fmt.Sprintf("Artist %02d", a), fmt.Sprintf("Album %02d", a))
			os.MkdirAll(dir, 0o755)
			os.WriteFile(filepath.Join(dir, fmt.Sprintf("%02d.flac", s)), seed, 0o644)
		}
	}
	b := start(t, data, music)
	// Wait for MPD to have scanned all 1200 songs.
	deadline := time.Now().Add(60 * time.Second)
	var r searchResult
	for {
		get(t, b, "/api/library/search?q=album+59", &r)
		if len(r.Songs) >= 20 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("library not scanned: %d songs", len(r.Songs))
		}
		time.Sleep(200 * time.Millisecond)
	}
	start := time.Now()
	for i := 0; i < 5; i++ {
		get(t, b, "/api/library/search?q=album+5", &r)
		var br browseResult
		get(t, b, "/api/library/browse", &br)
	}
	if d := time.Since(start) / 10; d > 300*time.Millisecond {
		t.Fatalf("a request takes %v on average", d)
	}
	if len(r.Songs) > 100 {
		t.Fatalf("a search returns too many songs: %d", len(r.Songs))
	}
}

func TestPlayAWholeFolderAndAnAlbumFromTheWebUI(t *testing.T) {
	data, music := quietBox(t)
	makeTagged(t, music, "Book/2.flac")
	makeTagged(t, music, "Book/1.flac")
	makeTagged(t, music, "x/b.flac", "album=Hits", "album_artist=Band", "track=2")
	makeTagged(t, music, "y/a.flac", "album=Hits", "album_artist=Band", "track=1")
	b := start(t, data, music)
	ev := b.events()

	b.post("/api/play", "folder", "Book")
	s := waitFor(t, ev, "folder", func(s state) bool { return s.Playback == "play" })
	if s.Card != "" {
		t.Fatalf("music from the web UI has no card: %+v", s)
	}
	checkQueue(t, b, "Book/1.flac", "Book/2.flac")

	b.post("/api/play", "album", "Hits", "album_artist", "Band")
	waitFor(t, ev, "album", func(s state) bool { return s.Song != nil && s.Song.File == "y/a.flac" })
	checkQueue(t, b, "y/a.flac", "x/b.flac")
}

func TestTappingASongPlaysItsFolderOrAlbumFromThere(t *testing.T) {
	data, music := quietBox(t)
	for _, f := range []string{"Book/1.flac", "Book/2.flac", "Book/3.flac"} {
		makeTagged(t, music, f)
	}
	makeTagged(t, music, "x/b.flac", "album=Hits", "track=2")
	makeTagged(t, music, "y/a.flac", "album=Hits", "track=1")
	makeTagged(t, music, "z/c.flac", "album=Hits", "track=3")
	b := start(t, data, music)
	ev := b.events()

	b.post("/api/play", "folder", "Book", "song", "Book/2.flac")
	waitFor(t, ev, "from the second song", func(s state) bool {
		return s.Playback == "play" && s.Song != nil && s.Song.File == "Book/2.flac"
	})
	// The whole folder is queued, so earlier songs stay reachable.
	checkQueue(t, b, "Book/1.flac", "Book/2.flac", "Book/3.flac")
	s := waitFor(t, ev, "index", func(s state) bool { return s.SongIndex == 1 })
	if s.Elapsed > 3 {
		t.Fatalf("should start the song from its beginning: %v", s.Elapsed)
	}

	b.post("/api/play", "album", "Hits", "song", "z/c.flac")
	waitFor(t, ev, "album song", func(s state) bool { return s.Song != nil && s.Song.File == "z/c.flac" })
	checkQueue(t, b, "y/a.flac", "x/b.flac", "z/c.flac")
}

func TestPlayingMusicThatDoesNotExistIsRefused(t *testing.T) {
	data, music := quietBox(t)
	makeTagged(t, music, "Book/1.flac")
	b := start(t, data, music)
	for _, kv := range [][]string{
		{"folder", "Nope"},
		{"album", "Nope"},
		{"folder", "Book", "song", "Book/gone.flac"},
		{},
	} {
		if c := postStatus(b, "/api/play", kv...); c != 400 {
			t.Fatalf("%v: %d", kv, c)
		}
	}
}

func TestMusicFromTheWebUIReplacesACardsMusicAndKeepsItsPosition(t *testing.T) {
	data, music := quietBox(t)
	for _, f := range []string{"Story/1.flac", "Story/2.flac", "Other/1.flac"} {
		makeMusic(t, music, f)
	}
	b := start(t, data, music)
	ev := b.events()
	playCard(t, b, "A", "folder", "Story")
	b.post("/api/play-song", "index", "1")
	waitFor(t, ev, "second song", func(s state) bool { return s.SongIndex == 1 })
	b.post("/api/seek", "value", "8")
	waitFor(t, ev, "8 s", func(s state) bool { return s.Elapsed >= 8 })

	b.post("/api/play", "folder", "Other")
	waitFor(t, ev, "other music", func(s state) bool { return s.Song != nil && s.Song.File == "Other/1.flac" && s.Card == "" })
	b.post("/dev/lift", "id", "A")

	// The card's position is where it was, though other music replaced it.
	b.post("/dev/place", "id", "A")
	s := waitFor(t, ev, "card resumes", func(s state) bool { return s.Card == "A" && s.Song != nil && s.Song.File == "Story/2.flac" })
	if s.Elapsed < 7 {
		t.Fatalf("the card should continue near 8 s: %v", s.Elapsed)
	}
}

// A song directly in the music folder is in no folder of its own, so it plays
// alone, as a card for it does, and not the whole library after it.
func TestASongDirectlyInTheMusicFolderPlaysAlone(t *testing.T) {
	data, music := quietBox(t)
	makeTagged(t, music, "memo.mp3")
	makeTagged(t, music, "other.mp3")
	makeTagged(t, music, "Book/1.flac")
	b := start(t, data, music)
	ev := b.events()

	if c := postStatus(b, "/api/play", "folder", "", "song", "memo.mp3"); c != 200 {
		t.Fatalf("playing a song directly in the music folder: %d", c)
	}
	waitFor(t, ev, "the song", func(s state) bool {
		return s.Playback == "play" && s.Song != nil && s.Song.File == "memo.mp3"
	})
	checkQueue(t, b, "memo.mp3")

	for _, kv := range [][]string{
		{"folder", "", "song", "gone.mp3"},
		{"folder", ""},
	} {
		if c := postStatus(b, "/api/play", kv...); c != 400 {
			t.Fatalf("%v: %d", kv, c)
		}
	}
	// Deleting still needs a named folder: an empty one would be all music.
	if c := postStatus(b, "/api/library/delete", "folder", ""); c != 400 {
		t.Fatalf("deleting without a folder name: %d", c)
	}
}
