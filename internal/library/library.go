// Package library reads folders, albums and songs from MPD's database, which
// is the only index of the music.
package library

import (
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Jonny1797/PhonieGo/internal/mpd"
)

// Song is a song with the metadata MPD knows. File is relative to the music folder.
type Song struct {
	File        string  `json:"file"`
	Title       string  `json:"title"`
	Artist      string  `json:"artist"`
	Album       string  `json:"album"`
	AlbumArtist string  `json:"album_artist"`
	Track       int     `json:"track"`
	Disc        int     `json:"disc"`
	Duration    float64 `json:"duration"`
}

// Folder is a folder of the music folder.
type Folder struct {
	Path string `json:"path"`
}

// Album is the songs with the same album name and album artist.
type Album struct {
	Album       string `json:"album"`
	AlbumArtist string `json:"album_artist"`
	Songs       int    `json:"songs"`
	// File is the song whose cover stands for the album.
	File string `json:"file"`
}

// Library reads from one MPD connection.
type Library struct{ mpd, covers *mpd.Client }

// New creates a library on an MPD connection.
func New(c *mpd.Client) *Library { return &Library{mpd: c} }

// Rescan makes MPD look for new and removed files and returns when it is
// done. Playback goes on meanwhile.
func (l *Library) Rescan() error {
	if _, err := l.mpd.Do("update"); err != nil {
		return err
	}
	for i := 0; i < 1200; i++ {
		st, err := l.mpd.Map("status")
		if err != nil {
			return err
		}
		if _, scanning := st["updating_db"]; !scanning {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return errors.New("the library scan takes too long")
}

// parse turns MPD's response into songs and folders.
func parse(ps []mpd.Pair) (songs []Song, folders []string) {
	var cur *Song
	for _, p := range ps {
		switch p.Key {
		case "file":
			songs = append(songs, Song{File: p.Value})
			cur = &songs[len(songs)-1]
			continue
		case "directory":
			folders = append(folders, p.Value)
			cur = nil
			continue
		case "playlist":
			cur = nil
			continue
		}
		if cur == nil {
			continue
		}
		switch p.Key {
		case "Title":
			cur.Title = p.Value
		case "Artist":
			cur.Artist = p.Value
		case "Album":
			cur.Album = p.Value
		case "AlbumArtist":
			cur.AlbumArtist = p.Value
		case "Track":
			cur.Track = leadingInt(p.Value)
		case "Disc":
			cur.Disc = leadingInt(p.Value)
		case "duration":
			cur.Duration, _ = strconv.ParseFloat(p.Value, 64)
		}
	}
	return
}

// leadingInt reads "3" and "3/12" as 3.
func leadingInt(s string) int {
	s, _, _ = strings.Cut(s, "/")
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

func (l *Library) all(path string) ([]Song, []string, error) {
	var args []string
	if path != "" {
		args = []string{path}
	}
	ps, err := l.mpd.Do("listallinfo", args...)
	if err != nil {
		return nil, nil, err
	}
	songs, folders := parse(ps)
	return songs, folders, nil
}

// Folders lists every folder, in natural order.
func (l *Library) Folders() ([]Folder, error) {
	ps, err := l.mpd.Do("listall")
	if err != nil {
		return nil, err
	}
	_, dirs := parse(ps)
	sort.SliceStable(dirs, func(i, j int) bool { return naturalPathLess(dirs[i], dirs[j]) })
	out := []Folder{}
	for _, d := range dirs {
		out = append(out, Folder{Path: d})
	}
	return out, nil
}

// FolderSongs lists the songs in a folder and its subfolders, in natural file name order.
// A folder that doesn't exist has no songs.
func (l *Library) FolderSongs(path string) ([]Song, error) {
	songs, _, err := l.all(path)
	if err != nil {
		if isMissing(err) {
			return nil, nil
		}
		return nil, err
	}
	sort.SliceStable(songs, func(i, j int) bool { return naturalPathLess(songs[i].File, songs[j].File) })
	return songs, nil
}

// Song returns one song by path, or nil if it doesn't exist.
func (l *Library) Song(path string) (*Song, error) {
	ps, err := l.mpd.Do("lsinfo", path)
	if err != nil {
		if isMissing(err) {
			return nil, nil
		}
		return nil, err
	}
	songs, _ := parse(ps)
	if len(songs) != 1 || songs[0].File != path {
		return nil, nil
	}
	return &songs[0], nil
}

// AlbumSongs lists an album by disc and track number. An empty albumArtist
// matches only songs without an album artist, as in Albums.
func (l *Library) AlbumSongs(album, albumArtist string) ([]Song, error) {
	// The album artist is compared here, not by MPD, which falls back to the
	// artist when a song has no album artist.
	ps, err := l.mpd.Do("find", "album", album)
	if err != nil {
		return nil, err
	}
	songs, _ := parse(ps)
	var out []Song
	for _, s := range songs {
		if s.Album == album && album != "" && s.AlbumArtist == albumArtist {
			out = append(out, s)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Disc != b.Disc {
			return a.Disc < b.Disc
		}
		if a.Track != b.Track {
			return a.Track < b.Track
		}
		return naturalPathLess(a.File, b.File)
	})
	return out, nil
}

// Albums lists every album, sorted by name and album artist.
func (l *Library) Albums() ([]Album, error) {
	songs, _, err := l.all("")
	if err != nil {
		return nil, err
	}
	return albumsOf(songs), nil
}

func albumsOf(songs []Song) []Album {
	idx := map[[2]string]int{}
	first := []coverSong{}
	out := []Album{}
	for _, s := range songs {
		if s.Album == "" {
			continue
		}
		k := [2]string{s.Album, s.AlbumArtist}
		i, ok := idx[k]
		c := coverSong{s.Disc, s.Track, s.File}
		if !ok {
			i = len(out)
			idx[k] = i
			out = append(out, Album{Album: s.Album, AlbumArtist: s.AlbumArtist, File: s.File})
			first = append(first, c)
		} else if c.less(first[i]) {
			out[i].File, first[i] = s.File, c
		}
		out[i].Songs++
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Album != out[j].Album {
			return naturalLess(out[i].Album, out[j].Album)
		}
		return naturalLess(out[i].AlbumArtist, out[j].AlbumArtist)
	})
	return out
}

// Queue lists the play queue in order.
func (l *Library) Queue() ([]Song, error) {
	ps, err := l.mpd.Do("playlistinfo")
	if err != nil {
		return nil, err
	}
	songs, _ := parse(ps)
	if songs == nil {
		songs = []Song{}
	}
	return songs, nil
}

func isMissing(err error) bool { return strings.Contains(err.Error(), "No such") }

var chunks = regexp.MustCompile(`\d+|\D+`)

// naturalLess compares so that "2" comes before "10", ignoring case.
func naturalLess(a, b string) bool {
	ca, cb := chunks.FindAllString(strings.ToLower(a), -1), chunks.FindAllString(strings.ToLower(b), -1)
	for i := 0; i < len(ca) && i < len(cb); i++ {
		if ca[i] == cb[i] {
			continue
		}
		na, ea := strconv.Atoi(ca[i])
		nb, eb := strconv.Atoi(cb[i])
		if ea == nil && eb == nil && na != nb {
			return na < nb
		}
		return ca[i] < cb[i]
	}
	if len(ca) != len(cb) {
		return len(ca) < len(cb)
	}
	return a < b
}

// naturalPathLess compares folder by folder, so "CD 2/x" comes before "CD 10/x".
func naturalPathLess(a, b string) bool {
	pa, pb := strings.Split(a, "/"), strings.Split(b, "/")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		if pa[i] != pb[i] {
			return naturalLess(pa[i], pb[i])
		}
	}
	return len(pa) < len(pb)
}

// Cover is a picture of a song.
type Cover struct {
	Data []byte
	MIME string
}

// SetCoverConn gives the library a connection of its own for pictures, so
// that loading them never waits for or delays the box.
func (l *Library) SetCoverConn(c *mpd.Client) { l.covers = c }

// Cover finds the picture inside the song file, or else an image such as
// cover.jpg in its folder. It returns nil if there is none.
func (l *Library) Cover(file string) (*Cover, error) {
	if l.covers == nil {
		return nil, nil
	}
	for _, cmd := range []string{"readpicture", "albumart"} {
		data, mime, err := l.covers.Binary(cmd, file)
		if errors.Is(err, mpd.ErrNoBinary) {
			continue
		}
		if err != nil {
			// MPD refuses songs it doesn't know with an ACK.
			if strings.HasPrefix(err.Error(), "mpd: ACK") {
				return nil, nil
			}
			return nil, err
		}
		if mime == "" {
			mime = http.DetectContentType(data)
		}
		return &Cover{Data: data, MIME: mime}, nil
	}
	return nil, nil
}

// coverSong orders the songs of an album as they play.
type coverSong struct {
	disc, track int
	file        string
}

func (a coverSong) less(b coverSong) bool {
	if a.disc != b.disc {
		return a.disc < b.disc
	}
	if a.track != b.track {
		return a.track < b.track
	}
	return naturalPathLess(a.file, b.file)
}

// FolderEntry is a folder shown in a grid. File is the first song in it, whose
// cover stands for the folder.
type FolderEntry struct {
	Path string `json:"path"`
	Name string `json:"name"`
	File string `json:"file"`
}

// Browse lists the folders directly in a folder ("" is the music folder), each
// with the first song in it, and the songs directly in it.
func (l *Library) Browse(path string) ([]FolderEntry, []Song, error) {
	songs, _, err := l.all(path)
	if err != nil {
		if isMissing(err) {
			return []FolderEntry{}, []Song{}, nil
		}
		return nil, nil, err
	}
	sort.SliceStable(songs, func(i, j int) bool { return naturalPathLess(songs[i].File, songs[j].File) })
	prefix := ""
	if path != "" {
		prefix = path + "/"
	}
	folders := []FolderEntry{}
	direct := []Song{}
	idx := map[string]int{}
	for _, s := range songs {
		rest, ok := strings.CutPrefix(s.File, prefix)
		if !ok {
			continue
		}
		name, _, nested := strings.Cut(rest, "/")
		if !nested {
			direct = append(direct, s)
			continue
		}
		if _, seen := idx[name]; !seen {
			idx[name] = len(folders)
			folders = append(folders, FolderEntry{Path: prefix + name, Name: name, File: s.File})
		}
	}
	sort.SliceStable(folders, func(i, j int) bool { return naturalLess(folders[i].Name, folders[j].Name) })
	return folders, direct, nil
}

// SearchResult is what a search finds.
type SearchResult struct {
	Folders []FolderEntry `json:"folders"`
	Albums  []Album       `json:"albums"`
	Songs   []Song        `json:"songs"`
}

// MaxSearchSongs limits the songs of a search, so that a short query stays quick.
const MaxSearchSongs = 100

// Search finds folders by name, albums by name or album artist, and songs by
// title, artist, album or file name, ignoring case. It reads the library once.
func (l *Library) Search(q string) (SearchResult, error) {
	res := SearchResult{Folders: []FolderEntry{}, Albums: []Album{}, Songs: []Song{}}
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return res, nil
	}
	songs, _, err := l.all("")
	if err != nil {
		return res, err
	}
	sort.SliceStable(songs, func(i, j int) bool { return naturalPathLess(songs[i].File, songs[j].File) })
	has := func(vals ...string) bool {
		for _, v := range vals {
			if strings.Contains(strings.ToLower(v), q) {
				return true
			}
		}
		return false
	}
	seenFolder := map[string]bool{}
	for _, s := range songs {
		parts := strings.Split(s.File, "/")
		for i := 1; i < len(parts); i++ {
			dir := strings.Join(parts[:i], "/")
			if !seenFolder[dir] {
				seenFolder[dir] = true
				if has(parts[i-1]) {
					res.Folders = append(res.Folders, FolderEntry{Path: dir, Name: parts[i-1], File: s.File})
				}
			}
		}
		if len(res.Songs) < MaxSearchSongs && has(s.Title, s.Artist, s.Album, strings.TrimSuffix(parts[len(parts)-1], filepathExt(parts[len(parts)-1])), strings.Join(parts[:len(parts)-1], "/")) {
			res.Songs = append(res.Songs, s)
		}
	}
	for _, al := range albumsOf(songs) {
		if has(al.Album, al.AlbumArtist) {
			res.Albums = append(res.Albums, al)
		}
	}
	return res, nil
}

func filepathExt(name string) string {
	if i := strings.LastIndex(name, "."); i > 0 {
		return name[i:]
	}
	return ""
}
