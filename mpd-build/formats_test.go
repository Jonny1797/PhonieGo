// Package mpdbuild proves that an MPD binary plays every format a box supports.
package mpdbuild

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/Jonny1797/PhonieGo/internal/mpd"
)

// The samples in testdata are 3 seconds long, made with
// ffmpeg -f lavfi -i sine=frequency=440:duration=3:sample_rate=48000 -ac 1 a.<format>
var formats = []string{"mp3", "m4a", "flac", "ogg", "opus"}

// TestMPDDecodesEveryFormat checks the MPD named by MPD_BIN, or the installed one.
func TestMPDDecodesEveryFormat(t *testing.T) {
	c := startMPD(t)
	for _, format := range formats {
		t.Run(format, func(t *testing.T) {
			sample, err := filepath.Abs(filepath.Join("testdata", "a."+format))
			if err != nil {
				t.Fatal(err)
			}
			do(t, c, "clear")
			do(t, c, "add", "file://"+sample)
			do(t, c, "play")

			// MPD's position only advances when decoded sound reaches the output.
			var status map[string]string
			for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
				if status, err = c.Map("status"); err != nil {
					t.Fatal(err)
				}
				if status["error"] != "" || status["state"] == "stop" {
					break
				}
				if elapsed, _ := strconv.ParseFloat(status["elapsed"], 64); elapsed > 0.5 {
					t.Logf("plays as %s", status["audio"])
					return
				}
			}
			t.Fatalf("not decoded: %v", status)
		})
	}
}

func do(t *testing.T, c *mpd.Client, cmd string, args ...string) {
	t.Helper()
	if _, err := c.Do(cmd, args...); err != nil {
		t.Fatal(err)
	}
}

// startMPD runs a silent MPD until the test ends.
func startMPD(t *testing.T) *mpd.Client {
	t.Helper()
	bin := os.Getenv("MPD_BIN")
	if bin == "" {
		bin = "mpd"
	}
	dir := t.TempDir()
	socket, conf := filepath.Join(dir, "socket"), filepath.Join(dir, "mpd.conf")
	config := "bind_to_address " + mpd.Quote(socket) + "\naudio_output {\n\ttype \"null\"\n\tname \"silent\"\n}\n"
	if err := os.WriteFile(conf, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "--no-daemon", "--stderr", conf)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	var err error
	for range 100 {
		var c *mpd.Client
		if c, err = mpd.Dial(socket); err == nil {
			t.Cleanup(func() { c.Close() })
			return c
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("MPD not reachable: %v", err)
	return nil
}
