// Package upload receives music from the web UI. Files are streamed to a
// temporary folder on the data partition and moved into the music folder only
// when the whole upload has arrived, so that an interrupted upload leaves
// nothing behind in the music.
package upload

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"

	"github.com/Jonny1797/PhonieGo/internal/store"
)

// audioExtensions are the formats the box's MPD can play.
var audioExtensions = []string{".mp3", ".m4a", ".flac", ".ogg", ".opus"}

// coverExtensions are images that MPD finds as the cover of a folder when
// they are called cover.*. A folder with a cover is uploaded as a whole.
var coverExtensions = []string{".jpg", ".png", ".webp"}

// Uploader handles uploads.
type Uploader struct {
	// MusicDir is the music folder; TmpDir is on the same partition as the
	// data and is emptied at the start.
	MusicDir, TmpDir string
	// MinFree is the space in bytes that must stay free, so that cards and
	// resume positions can still be saved.
	MinFree uint64
	// Rescan makes the library notice new files and returns when it is done.
	Rescan func() error
	// Begin is called when an upload starts, and refuses it during an update;
	// the function it returns, when it ends. The box doesn't count as idle in
	// between.
	Begin func() (end func(), ok bool)

	// moving lets one upload at a time put files into the music folder, so
	// that none overwrites or undoes the files of another.
	moving sync.Mutex
}

// Clean removes the leftovers of uploads that were interrupted by a power cut
// or a restart.
func (u *Uploader) Clean() error {
	if err := os.RemoveAll(u.TmpDir); err != nil {
		return err
	}
	return os.MkdirAll(u.TmpDir, 0o755)
}

type problem struct {
	status int
	Code   string   `json:"error"`
	Files  []string `json:"files,omitempty"`
	Msg    string   `json:"message"`
}

func (p *problem) Error() string { return p.Msg }

func bad(code, format string, args ...any) *problem {
	return &problem{status: http.StatusBadRequest, Code: code, Msg: fmt.Sprintf(format, args...)}
}

var errFull = &problem{status: http.StatusInsufficientStorage, Code: "storage_full",
	Msg: "There is not enough space left on the box."}

var errUpdating = &problem{status: http.StatusConflict, Code: "update_running",
	Msg: "The box is updating. Upload again when it has finished."}

// ServeHTTP receives a multipart form: first the field "folder" (the folder
// of the music folder to add to, new or existing, empty for the top), then
// files. A file's name may be a relative path such as "Album/01.mp3", which
// is what a browser sends for a whole folder.
func (u *Uploader) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var n int
	var err error = errUpdating
	end, ok := func() {}, true
	if u.Begin != nil {
		end, ok = u.Begin()
	}
	if ok {
		defer end()
		n, err = u.receive(r)
	}
	w.Header().Set("Content-Type", "application/json")
	var p *problem
	if errors.As(err, &p) {
		w.WriteHeader(p.status)
		json.NewEncoder(w).Encode(p)
		return
	}
	if err != nil {
		log.Printf("upload: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(problem{Code: "failed", Msg: "The upload failed."})
		return
	}
	json.NewEncoder(w).Encode(map[string]int{"files": n})
}

func (u *Uploader) free() (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(u.TmpDir, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}

// enough says whether need more bytes still leave MinFree free.
func (u *Uploader) enough(need uint64) (bool, error) {
	free, err := u.free()
	if err != nil {
		return false, err
	}
	return free >= u.MinFree && free-u.MinFree >= need, nil
}

func (u *Uploader) receive(r *http.Request) (int, error) {
	if r.ContentLength > 0 {
		ok, err := u.enough(uint64(r.ContentLength))
		if err != nil {
			return 0, err
		}
		if !ok {
			return 0, errFull
		}
	}
	mr, err := r.MultipartReader()
	if err != nil {
		return 0, bad("not_multipart", "The upload is not a form with files.")
	}
	if err := os.MkdirAll(u.TmpDir, 0o755); err != nil {
		return 0, err
	}
	work, err := os.MkdirTemp(u.TmpDir, "up-")
	if err != nil {
		return 0, err
	}
	// Whatever happens, nothing stays in the temporary folder.
	defer os.RemoveAll(work)

	var (
		folder      string
		files       []string // relative paths, clean
		unsupported []string
	)
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, err // the upload was interrupted
		}
		name := rawFileName(part)
		if name == "" {
			if part.FormName() == "folder" {
				if len(files) > 0 || len(unsupported) > 0 {
					return 0, bad("folder_late", "The folder must be sent before the files.")
				}
				b, err := io.ReadAll(io.LimitReader(part, 4096))
				if err != nil {
					return 0, err
				}
				if folder, err = cleanPath(string(b), true); err != nil {
					return 0, err
				}
			}
			continue
		}
		rel, err := cleanPath(name, false)
		if err != nil {
			return 0, err
		}
		if !supported(rel) {
			// Go on reading so that every unsupported file is named.
			unsupported = append(unsupported, rel)
			continue
		}
		if len(unsupported) > 0 {
			continue
		}
		if err := u.receiveFile(work, rel, part); err != nil {
			return 0, err
		}
		files = append(files, rel)
	}
	if len(unsupported) > 0 {
		sort.Strings(unsupported)
		return 0, &problem{status: http.StatusUnsupportedMediaType, Code: "unsupported_files", Files: unsupported,
			Msg: "These files are not supported: " + strings.Join(unsupported, ", ") +
				". Supported are " + strings.Join(audioExtensions, ", ") + " and cover.jpg, cover.png or cover.webp."}
	}
	if len(files) == 0 {
		return 0, bad("no_files", "There are no files in the upload.")
	}
	if err := u.move(work, folder, files); err != nil {
		return 0, err
	}
	if u.Rescan != nil {
		if err := u.Rescan(); err != nil {
			return 0, fmt.Errorf("rescan: %w", err)
		}
	}
	return len(files), nil
}

// orFull turns the error of a full disk into the answer for it.
func orFull(err error) error {
	if errors.Is(err, syscall.ENOSPC) {
		return errFull
	}
	return err
}

// receiveFile streams one file into the temporary folder and flushes it to disk, so
// that a power cut after move leaves the whole file.
func (u *Uploader) receiveFile(work, rel string, src io.Reader) error {
	dst := filepath.Join(work, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	buf := make([]byte, 256<<10)
	var sinceCheck int
	for {
		n, rerr := src.Read(buf)
		if n > 0 {
			if sinceCheck += n; sinceCheck >= 1<<20 || sinceCheck == n {
				ok, err := u.enough(uint64(n))
				if err != nil {
					return err
				}
				if !ok {
					return errFull
				}
				sinceCheck = n % (1 << 20)
			}
			if _, err := f.Write(buf[:n]); err != nil {
				return orFull(err)
			}
		}
		if rerr == io.EOF {
			if err := f.Sync(); err != nil {
				return orFull(err)
			}
			return f.Close()
		}
		if rerr != nil {
			return rerr
		}
	}
}

// move puts the received files into the music folder. When it returns without
// an error, their names and new folders are on disk.
func (u *Uploader) move(work, folder string, files []string) error {
	u.moving.Lock()
	defer u.moving.Unlock()
	// Check all first: a bad name adds nothing.
	for _, rel := range files {
		ok, err := u.inside(path.Dir(path.Join(folder, rel)))
		if err != nil {
			return err
		}
		if !ok {
			return bad("bad_path", "The name %q leads outside the music folder.", path.Join(folder, rel))
		}
	}
	// Nothing in the music is overwritten, so undo can't lose anything either.
	var exist []string
	for _, rel := range files {
		name := path.Join(folder, rel)
		_, err := os.Lstat(filepath.Join(u.MusicDir, filepath.FromSlash(name)))
		if err == nil {
			exist = append(exist, name)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if len(exist) > 0 {
		sort.Strings(exist)
		return &problem{status: http.StatusConflict, Code: "exists", Files: exist,
			Msg: "These files already exist: " + strings.Join(exist, ", ") + ". Delete them first to replace them."}
	}
	var moved, made []string
	for _, rel := range files {
		target := filepath.Join(u.MusicDir, filepath.FromSlash(path.Join(folder, rel)))
		// The names were checked already; this is the last line of defence.
		if !strings.HasPrefix(target, filepath.Clean(u.MusicDir)+string(filepath.Separator)) {
			return bad("bad_path", "The name %q leads outside the music folder.", rel)
		}
		made = append(made, missingFolders(filepath.Dir(target))...)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			u.undo(moved, made)
			return err
		}
		if err := moveFile(filepath.Join(work, filepath.FromSlash(rel)), target); err != nil {
			u.undo(moved, made)
			return err
		}
		moved = append(moved, target)
	}
	if err := u.syncFolders(moved); err != nil {
		u.undo(moved, made)
		return err
	}
	return nil
}

// missingFolders lists the folders that must be created for dir to exist,
// outermost first.
func missingFolders(dir string) []string {
	var missing []string
	for ; ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
			slices.Reverse(missing)
			return missing
		}
		missing = append(missing, dir)
	}
}

// syncFolders flushes the folders that hold the files, up to the music folder:
// any of them may be new, also from another upload that hasn't synced it yet.
func (u *Uploader) syncFolders(files []string) error {
	root := filepath.Clean(u.MusicDir)
	synced := map[string]bool{}
	for _, f := range files {
		for dir := filepath.Dir(f); !synced[dir]; dir = filepath.Dir(dir) {
			if err := store.SyncDir(dir); err != nil {
				return err
			}
			synced[dir] = true
			if dir == root {
				break
			}
		}
	}
	return nil
}

// inside says whether a folder below the music folder, which may not exist
// yet, is really inside it once symbolic links are followed.
func (u *Uploader) inside(rel string) (bool, error) {
	root, err := filepath.EvalSymlinks(u.MusicDir)
	if err != nil {
		return false, err
	}
	for dir := filepath.FromSlash(rel); ; dir = filepath.Dir(dir) {
		p := filepath.Join(root, dir)
		if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
			continue // to be created: the folder it goes into decides
		}
		p, err := filepath.EvalSymlinks(p)
		if errors.Is(err, os.ErrNotExist) {
			return false, nil // a link to nowhere
		}
		if err != nil {
			return false, err
		}
		return p == root || strings.HasPrefix(p, root+string(filepath.Separator)), nil
	}
}

// undo removes the moved files and the folders made for them. A folder that
// something else was put into in the meantime stays.
func (u *Uploader) undo(moved, made []string) {
	for _, p := range moved {
		os.Remove(p)
	}
	for _, p := range slices.Backward(made) {
		os.Remove(p)
	}
}

// moveFile renames, or copies if the folders are on different partitions.
func moveFile(from, to string) error {
	err := os.Rename(from, to)
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.CreateTemp(filepath.Dir(to), ".upload-")
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(out.Name(), to)
	}
	if err != nil {
		os.Remove(out.Name())
	}
	return err
}

// rawFileName returns the file name of a part including any folders: Go's
// Part.FileName drops them. It is empty for a field that is not a file.
func rawFileName(p *multipart.Part) string {
	_, params, err := mime.ParseMediaType(p.Header.Get("Content-Disposition"))
	if err != nil {
		return ""
	}
	return params["filename"]
}

// cleanPath checks a folder or file name from the client: relative, with
// plain names only, so it can't lead outside the music folder. Browsers use
// "/" in paths. Names starting with a dot are refused, which keeps hidden
// files out of the music.
func cleanPath(name string, allowEmpty bool) (string, error) {
	if name == "" && allowEmpty {
		return "", nil
	}
	if name == "" || strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\\\x00") {
		return "", bad("bad_path", "The name %q is not allowed.", name)
	}
	for _, c := range strings.Split(name, "/") {
		if c == "" || strings.HasPrefix(c, ".") || strings.ContainsFunc(c, func(r rune) bool { return r < ' ' }) {
			return "", bad("bad_path", "The name %q is not allowed.", name)
		}
	}
	if !filepath.IsLocal(filepath.FromSlash(name)) {
		return "", bad("bad_path", "The name %q is not allowed.", name)
	}
	return name, nil
}

// supported says whether the box accepts a file by its name.
func supported(rel string) bool {
	base := strings.ToLower(path.Base(rel))
	ext := path.Ext(base)
	if slices.Contains(audioExtensions, ext) {
		return true
	}
	return strings.TrimSuffix(base, ext) == "cover" && slices.Contains(coverExtensions, ext)
}
