package e2e

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type impact struct {
	Songs int `json:"songs"`
	Cards []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"cards"`
}

func (b *box) impact(t *testing.T, kv ...string) impact {
	t.Helper()
	var r impact
	b.getJSON("/api/library/impact?"+query(kv), &r)
	return r
}

func query(kv []string) string {
	v := url.Values{}
	for i := 0; i < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	return v.Encode()
}

// status posts and returns the status code and the body.
func (b *box) status(t *testing.T, path string, kv ...string) (int, string) {
	t.Helper()
	v := url.Values{}
	for i := 0; i < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	resp, err := http.PostForm(b.base+path, v)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	return resp.StatusCode, ""
}

func exists(music, rel string) bool {
	_, err := os.Stat(filepath.Join(music, rel))
	return err == nil
}

func (r impact) ids() []string {
	out := []string{}
	for _, c := range r.Cards {
		out = append(out, c.ID)
	}
	return out
}

func TestDeleteAFolderAndTheLibraryFollows(t *testing.T) {
	data, music := quietBox(t)
	makeTagged(t, music, "Kids/Story/1.flac")
	makeTagged(t, music, "Kids/Story/2.flac")
	makeTagged(t, music, "Kids/Songs/a.flac")
	b := start(t, data, music)

	if code, _ := b.status(t, "/api/library/delete", "folder", "Kids/Story"); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	if exists(music, "Kids/Story") || !exists(music, "Kids/Songs/a.flac") {
		t.Fatalf("files: %v", tree(t, music))
	}
	// The scan is done when the request returns.
	got := b.browse(t, "Kids")
	if len(got.Folders) != 1 || got.Folders[0].Path != "Kids/Songs" {
		t.Fatalf("folders after deletion: %+v", got.Folders)
	}
}

func TestDeleteSongsAndAlbums(t *testing.T) {
	data, music := quietBox(t)
	makeTagged(t, music, "A/1.flac", "album=Blue", "album_artist=Band")
	makeTagged(t, music, "B/2.flac", "album=Blue", "album_artist=Band")
	makeTagged(t, music, "B/3.flac", "album=Green", "album_artist=Band")
	makeTagged(t, music, "B/4.flac")
	b := start(t, data, music)

	if code, _ := b.status(t, "/api/library/delete", "song", "B/4.flac"); code != 200 {
		t.Fatalf("delete song: %d", code)
	}
	if exists(music, "B/4.flac") || !exists(music, "B/3.flac") {
		t.Fatalf("files: %v", tree(t, music))
	}
	// An album goes with its songs from every folder, and an emptied folder with it.
	if code, _ := b.status(t, "/api/library/delete", "album", "Blue", "album_artist", "Band"); code != 200 {
		t.Fatalf("delete album: %d", code)
	}
	if want := []string{"B/3.flac"}; !reflect.DeepEqual(tree(t, music), want) {
		t.Fatalf("files: %v, want %v", tree(t, music), want)
	}
	if exists(music, "A") {
		t.Fatal("the emptied folder A is still there")
	}
	var albums []struct{ Album string }
	b.getJSON("/api/library/albums", &albums)
	if len(albums) != 1 || albums[0].Album != "Green" {
		t.Fatalf("albums: %+v", albums)
	}
}

func TestDeleteWarningNamesEveryCardThatIsAffected(t *testing.T) {
	data, music := quietBox(t)
	makeTagged(t, music, "Kids/Story/1.flac", "album=Tales", "album_artist=Anna")
	makeTagged(t, music, "Kids/Story/2.flac", "album=Tales", "album_artist=Anna")
	makeTagged(t, music, "Kids/Songs/a.flac")
	makeTagged(t, music, "Other/x.flac")
	writeCards(t, data, `{"version":1,"cards":{
	 "FOLDER":{"name":"Story card","music":{"type":"folder","path":"Kids/Story"}},
	 "PARENT":{"name":"All kids","music":{"type":"folder","path":"Kids"}},
	 "ALBUM":{"name":"Tales card","music":{"type":"album","album":"Tales","album_artist":"Anna"}},
	 "SONG":{"music":{"type":"song","path":"Kids/Story/2.flac"}},
	 "OTHERSONG":{"music":{"type":"song","path":"Kids/Songs/a.flac"}},
	 "ELSEWHERE":{"music":{"type":"folder","path":"Other"}},
	 "COMMANDS":{"commands":["play_pause"]}}}`)
	b := start(t, data, music)

	got := b.impact(t, "folder", "Kids/Story")
	if want := []string{"ALBUM", "FOLDER", "PARENT", "SONG"}; !reflect.DeepEqual(got.ids(), want) || got.Songs != 2 {
		t.Fatalf("deleting the folder: %+v, want %v", got, want)
	}
	if got.Cards[1].Name != "Story card" {
		t.Fatalf("names: %+v", got.Cards)
	}
	// One song of the album: cards for the album, its folder and the song itself.
	if got := b.impact(t, "song", "Kids/Story/2.flac"); !reflect.DeepEqual(got.ids(), []string{"ALBUM", "FOLDER", "PARENT", "SONG"}) {
		t.Fatalf("deleting a song: %v", got.ids())
	}
	if got := b.impact(t, "album", "Tales", "album_artist", "Anna"); !reflect.DeepEqual(got.ids(), []string{"ALBUM", "FOLDER", "PARENT", "SONG"}) {
		t.Fatalf("deleting the album: %v", got.ids())
	}
	if got := b.impact(t, "folder", "Other"); !reflect.DeepEqual(got.ids(), []string{"ELSEWHERE"}) {
		t.Fatalf("deleting Other: %v", got.ids())
	}
	// Asking deletes nothing.
	if len(tree(t, music)) != 4 {
		t.Fatalf("files: %v", tree(t, music))
	}
}

func TestCardsWhoseMusicIsGoneAreBrokenAndStayRegistered(t *testing.T) {
	data, music := quietBox(t)
	makeTagged(t, music, "Story/1.flac")
	makeTagged(t, music, "Other/1.flac")
	writeCards(t, data, `{"version":1,"cards":{
	 "S":{"name":"Story","music":{"type":"folder","path":"Story"}},
	 "O":{"music":{"type":"folder","path":"Other"}}}}`)
	b := start(t, data, music)
	ev := b.events()

	if code, _ := b.status(t, "/api/library/delete", "folder", "Story"); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	b.post("/dev/place", "id", "S")
	waitFor(t, ev, "the broken card", func(s state) bool { return s.BrokenCard == "S" })
	if n, _ := countCards(data); n != 2 {
		t.Fatalf("cards left: %d", n)
	}
	raw, _ := os.ReadFile(filepath.Join(data, "cards.json"))
	if !strings.Contains(string(raw), `"Story"`) {
		t.Fatalf("the card was changed: %s", raw)
	}
	// The card whose music is still there plays.
	b.post("/dev/lift", "id", "S")
	playCard(t, b, "O", "folder", "Other")
}

func TestDeletingTheMusicThatPlaysStopsItCleanly(t *testing.T) {
	data, music := quietBox(t)
	makeTagged(t, music, "Story/1.flac")
	makeTagged(t, music, "Story/2.flac")
	makeTagged(t, music, "Other/1.flac")
	b := start(t, data, music)
	ev := b.events()
	playCard(t, b, "S", "folder", "Story")

	if code, _ := b.status(t, "/api/library/delete", "folder", "Story"); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	s := waitFor(t, ev, "stopped", func(s state) bool { return s.Playback == "stop" })
	if s.Song != nil || len(s.Queue) != 0 || s.Card != "" {
		t.Fatalf("state after deleting the playing music: %+v", s)
	}
	// The player still works.
	b.post("/api/play", "folder", "Other")
	waitFor(t, ev, "playing again", func(s state) bool { return s.Playback == "play" && len(s.Queue) == 1 })
	command(b, "play_pause")
	waitFor(t, ev, "paused", isPaused)
}

func TestDeletingThePlayingSongGoesOnWithTheNext(t *testing.T) {
	data, music := quietBox(t)
	makeMusic(t, music, "Story/1.flac")
	makeMusic(t, music, "Story/2.flac")
	b := start(t, data, music)
	ev := b.events()
	playCard(t, b, "S", "folder", "Story")

	if code, _ := b.status(t, "/api/library/delete", "song", "Story/1.flac"); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	s := waitFor(t, ev, "the next song", func(s state) bool {
		return s.Playback == "play" && s.Song != nil && s.Song.File == "Story/2.flac" && len(s.Queue) == 1
	})
	if s.Card != "S" {
		t.Fatalf("card: %q", s.Card)
	}
}

func TestDeletionCannotReachOutsideTheMusicFolder(t *testing.T) {
	root := t.TempDir()
	data, music := filepath.Join(root, "data"), filepath.Join(root, "music")
	outside := filepath.Join(root, "secret")
	for _, d := range []string{data, music, outside} {
		os.MkdirAll(d, 0o755)
	}
	writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":80,"startup_sound":false}`)
	makeTagged(t, music, "Story/1.flac")
	makeTagged(t, outside, "x/1.flac")
	if err := os.Symlink(outside, filepath.Join(music, "Link")); err != nil {
		t.Fatal(err)
	}
	b := start(t, data, music)

	for _, kv := range [][]string{
		{"folder", "../secret"}, {"folder", "../../etc"}, {"folder", "/etc"}, {"folder", "Story/../../secret"},
		{"folder", "Story/.."}, {"folder", "."}, {"folder", "./"}, {"folder", `..\secret`},
		{"folder", "Link/x"}, {"song", "Link/x/1.flac"}, {"song", "../secret/x/1.flac"}, {"song", "/etc/passwd"},
	} {
		if code, _ := b.status(t, "/api/library/delete", kv...); code == 200 {
			t.Errorf("%v: deleted", kv)
		}
	}
	if !exists(outside, "x/1.flac") || !exists(music, "Story/1.flac") {
		t.Fatalf("something was deleted: %v %v", tree(t, outside), tree(t, music))
	}
	// A link itself can be deleted, but not what it points to.
	b.status(t, "/api/library/delete", "folder", "Link")
	if !exists(outside, "x/1.flac") {
		t.Fatal("the target of the link was deleted")
	}
	if !exists(music, "Story/1.flac") {
		t.Fatal("music is gone")
	}
}

func TestDeletingMissingMusicIsRefused(t *testing.T) {
	data, music := quietBox(t)
	makeTagged(t, music, "Story/1.flac")
	b := start(t, data, music)
	for _, kv := range [][]string{{"folder", "Nope"}, {"song", "Story/9.flac"}, {"album", "None"}, {}} {
		if code, _ := b.status(t, "/api/library/delete", kv...); code != 404 && code != 400 {
			t.Errorf("%v: %d", kv, code)
		}
	}
}

func TestRescanFindsMusicCopiedOverSSH(t *testing.T) {
	data, music := quietBox(t)
	makeTagged(t, music, "Story/1.flac")
	b := start(t, data, music)

	makeTagged(t, music, "Copied/1.flac")
	if got := b.browse(t, ""); len(got.Folders) != 1 {
		t.Fatalf("before the rescan: %+v", got.Folders)
	}
	b.post("/api/rescan")
	if got := b.browse(t, ""); len(got.Folders) != 2 {
		t.Fatalf("after the rescan: %+v", got.Folders)
	}
	// Music that was removed by hand goes too.
	os.RemoveAll(filepath.Join(music, "Story"))
	b.post("/api/rescan")
	if got := b.browse(t, ""); len(got.Folders) != 1 || got.Folders[0].Path != "Copied" {
		t.Fatalf("after removing by hand: %+v", got.Folders)
	}
}

func TestTheStateShowsWhileTheLibraryScans(t *testing.T) {
	data, music := quietBox(t)
	// Enough songs for a scan that lasts a moment.
	for i := 0; i < 150; i++ {
		makeTagged(t, music, "Many/"+strings.Repeat("a", 1)+string(rune('a'+i%26))+string(rune('a'+i/26))+".flac")
	}
	b := start(t, data, music)
	ev := b.events()
	waitFor(t, ev, "an idle library", func(s state) bool { return !s.Scanning })
	os.RemoveAll(filepath.Join(music, "Many"))
	for i := 0; i < 150; i++ {
		makeTagged(t, music, "More/"+string(rune('a'+i%26))+string(rune('a'+i/26))+".flac")
	}
	done := make(chan struct{})
	go func() { b.post("/api/rescan"); close(done) }()
	waitFor(t, ev, "the scan to show", func(s state) bool { return s.Scanning })
	<-done
	waitFor(t, ev, "the scan to end", func(s state) bool { return !s.Scanning })
}
