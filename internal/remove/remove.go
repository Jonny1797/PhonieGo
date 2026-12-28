// Package remove deletes music from the music folder, and never anything
// outside it.
package remove

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Errors of Folder and Files.
var (
	ErrBadPath  = errors.New("the path leads outside the music folder")
	ErrNotFound = errors.New("no such music")
)

// Remover deletes below MusicDir.
type Remover struct{ MusicDir string }

// resolve turns a path relative to the music folder into a real path inside
// it. The folder the path is in is resolved through symbolic links and must
// stay inside the music folder; the last part may itself be a link, which is
// then removed without touching what it points to.
func (r *Remover) resolve(rel string) (string, error) {
	if rel == "" || strings.Contains(rel, `\`) || strings.ContainsRune(rel, 0) || !filepath.IsLocal(rel) {
		return "", ErrBadPath
	}
	for _, part := range strings.Split(rel, "/") {
		if part == ".." {
			return "", ErrBadPath
		}
	}
	// The music folder itself is never deleted.
	if filepath.Clean(rel) == "." {
		return "", ErrBadPath
	}
	root, err := filepath.EvalSymlinks(r.MusicDir)
	if err != nil {
		return "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Join(root, filepath.Dir(filepath.Clean(rel))))
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if parent != root && !strings.HasPrefix(parent, root+string(filepath.Separator)) {
		return "", ErrBadPath
	}
	return filepath.Join(parent, filepath.Base(rel)), nil
}

// Folder deletes a folder with everything in it.
func (r *Remover) Folder(rel string) error {
	p, err := r.resolve(rel)
	if err != nil {
		return err
	}
	fi, err := os.Lstat(p)
	if errors.Is(err, os.ErrNotExist) || (err == nil && !fi.IsDir()) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return os.RemoveAll(p)
}

// Files deletes files, then the folders that this leaves empty.
func (r *Remover) Files(rels []string) error {
	// Check all first: a bad name deletes nothing.
	paths := make([]string, len(rels))
	for i, rel := range rels {
		p, err := r.resolve(rel)
		if err != nil {
			return err
		}
		paths[i] = p
	}
	root, err := filepath.EvalSymlinks(r.MusicDir)
	if err != nil {
		return err
	}
	for _, p := range paths {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		for d := filepath.Dir(p); d != root && strings.HasPrefix(d, root+string(filepath.Separator)); d = filepath.Dir(d) {
			if os.Remove(d) != nil { // not empty
				break
			}
		}
	}
	return nil
}
