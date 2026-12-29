package e2e

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// startTraced starts the program under strace. The returned function stops the
// box and gives the traced system calls, in the order they were made.
func startTraced(t *testing.T, data, music string, options ...string) (*box, func() []string) {
	t.Helper()
	strace, err := exec.LookPath("strace")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal(err)
		}
		t.Skip("strace is not installed")
	}
	// The wrapper lets the program be started like any other. With -D it stays
	// the test's own child process, so that stopping it works as usual.
	dir := t.TempDir()
	out, wrapper := filepath.Join(dir, "trace"), filepath.Join(dir, "phoniego")
	script := "#!/bin/sh\nexec '" + strace + "' -D -f -y -s 200 -o '" + out + "' '" +
		strings.Join(options, "' '") + "' '" + binary + "' \"$@\"\n"
	if err := os.WriteFile(wrapper, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	b := startProgram(t, wrapper, data, music)
	return b, func() []string {
		t.Helper()
		b.stop()
		// strace writes the last lines after the program has ended.
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
			trace, _ := os.ReadFile(out)
			lines := strings.Split(strings.TrimSpace(string(trace)), "\n")
			if strings.Contains(lines[len(lines)-1], "+++ ") {
				return lines
			}
		}
		t.Fatal("strace didn't finish")
		return nil
	}
}

// findCall finds the first system call after the given line that contains all parts.
func findCall(t *testing.T, trace []string, after int, parts ...string) int {
	t.Helper()
next:
	for i := after + 1; i < len(trace); i++ {
		for _, p := range parts {
			if !strings.Contains(trace[i], p) {
				continue next
			}
		}
		return i
	}
	t.Fatalf("no system call %q after line %d", parts, after)
	return 0
}

func TestFinishedUploadIsOnTheStorage(t *testing.T) {
	data, music := setup(t)
	b, stop := startTraced(t, data, music, "-e", "trace=fsync,write,mkdir,mkdirat,rename,renameat,renameat2")
	s := song(t)
	if r := b.upload(t, "New", upFile{"Part 1/a.flac", s}, upFile{"b.flac", s}); r.Status != 200 {
		t.Fatalf("upload: %+v", r)
	}
	trace := stop()
	answer := findCall(t, trace, -1, "write(", "HTTP/1.1 200", `\"files\":2`)
	beforeAnswer := func(what string, line int) {
		t.Helper()
		if line > answer {
			t.Errorf("%s only after the upload was reported as finished", what)
		}
	}
	for _, name := range []string{"Part 1/a.flac", "b.flac"} {
		target := filepath.Join(music, "New", name)
		synced := findCall(t, trace, -1, "fsync(", "/uploads/up-", name+">")
		moved := findCall(t, trace, -1, "rename", `"`+target+`"`)
		if synced > moved {
			t.Errorf("%s was moved into the music before its content was synced", name)
		}
		beforeAnswer("the name of "+name+" was synced", findCall(t, trace, moved, "fsync(", "<"+filepath.Dir(target)+">"))
	}
	for _, folder := range []string{"New", "New/Part 1"} {
		p := filepath.Join(music, folder)
		made := findCall(t, trace, -1, "mkdir", `"`+p+`"`)
		beforeAnswer("the new folder "+folder+" was synced", findCall(t, trace, made, "fsync(", "<"+filepath.Dir(p)+">"))
	}
}

func TestUploadThatCannotBeSyncedFailsAndLeavesNothing(t *testing.T) {
	data, music := setup(t)
	// Only syncing the music folder itself fails, which is the last step.
	b, stop := startTraced(t, data, music, "-P", music, "-e", "trace=fsync", "-e", "inject=fsync:error=EIO")
	s := song(t)
	r := b.upload(t, "New/Folder", upFile{"Part 1/a.flac", s}, upFile{"b.flac", s})
	if r.Status != http.StatusInternalServerError || r.Error != "failed" {
		t.Errorf("want the upload reported as failed: %+v", r)
	}
	// An existing folder stays, with what was in it.
	r = b.upload(t, "Story", upFile{"Part 1/a.flac", s}, upFile{"b.flac", s})
	if r.Status != http.StatusInternalServerError || r.Error != "failed" {
		t.Errorf("want the upload into an existing folder reported as failed: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(music, "New")); err == nil {
		t.Error("the new folder stayed in the music")
	}
	if _, err := os.Stat(filepath.Join(music, "Story/Part 1")); err == nil {
		t.Error("the new folder in the existing one stayed in the music")
	}
	if got := strings.Join(tree(t, music), ","); got != "Other/01.flac,Story/01.flac" {
		t.Errorf("music after the failed uploads: %s", got)
	}
	if left := tree(t, filepath.Join(data, "uploads")); len(left) != 0 {
		t.Errorf("leftovers: %v", left)
	}
	findCall(t, stop(), -1, "fsync(", "<"+music+">", "INJECTED")
}

func TestUploadFailsIfASongCannotBeSynced(t *testing.T) {
	data, music := setup(t)
	known := filepath.Join(data, "known.flac")
	b, stop := startTraced(t, data, music, "-P", known, "-e", "trace=fsync", "-e", "inject=fsync:error=EIO")
	u := startSlowUpload(t, b, data, "New", "a.flac")
	// strace needs the exact path of the file whose sync fails, but the
	// temporary folder has a random name. So give the open file a known name,
	// and link it back: without the failing sync, the upload would succeed.
	received, err := filepath.Glob(filepath.Join(data, "uploads/up-*/a.flac"))
	if err != nil || len(received) != 1 {
		t.Fatalf("want one file being received, got %v (%v)", received, err)
	}
	if err := os.Rename(received[0], known); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(known, received[0]); err != nil {
		t.Fatal(err)
	}
	if r := u.finish(t); r.Status != http.StatusInternalServerError {
		t.Errorf("want the upload reported as failed: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(music, "New")); err == nil {
		t.Errorf("the failed upload is in the music: %v", tree(t, music))
	}
	if left := tree(t, filepath.Join(data, "uploads")); len(left) != 0 {
		t.Errorf("leftovers: %v", left)
	}
	findCall(t, stop(), -1, "fsync(", "<"+known+">", "INJECTED")
}
