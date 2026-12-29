package hw

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// SystemClock is the real clock.
type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now() }

// ProgramPower switches the system off with a program such as poweroff.
type ProgramPower struct{ Program string }

func (p ProgramPower) Shutdown() error {
	if out, err := exec.Command(p.Program).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", p.Program, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// SoundCard is an ALSA card.
type SoundCard struct {
	ID string
	// Root is the folder that holds /proc and /dev; tests use another than "/".
	Root string
}

// Wait waits until the card can play. Without the wait, MPD finds no output
// and only tries again seconds later.
func (c SoundCard) Wait(ctx context.Context, limit time.Duration) error {
	return poll(ctx, limit, "sound card "+c.ID+" not found", func() bool {
		// /proc/asound/<ID> is a link to card0, whose player is pcmC0D0p.
		card, err := os.Readlink(filepath.Join(c.Root, "proc/asound", c.ID))
		if err != nil {
			return false
		}
		_, err = os.Stat(filepath.Join(c.Root, "dev/snd", "pcmC"+strings.TrimPrefix(card, "card")+"D0p"))
		return err == nil
	})
}

// WaitForSamples waits until the card has processed samples, which is when a
// sound really plays.
func (c SoundCard) WaitForSamples(ctx context.Context, limit time.Duration) error {
	return poll(ctx, limit, "sound card "+c.ID+" played nothing", func() bool {
		files, _ := filepath.Glob(filepath.Join(c.Root, "proc/asound", c.ID, "pcm0p/sub*/status"))
		for _, f := range files {
			status, _ := os.ReadFile(f)
			running, samples := false, false
			for _, line := range strings.Split(string(status), "\n") {
				k, v, _ := strings.Cut(line, ":")
				k, v = strings.TrimSpace(k), strings.TrimSpace(v)
				running = running || k == "state" && v == "RUNNING"
				samples = samples || k == "hw_ptr" && v != "0"
			}
			if running && samples {
				return true
			}
		}
		return false
	})
}

// poll waits until ok returns true, and fails with what after the limit.
func poll(ctx context.Context, limit time.Duration, what string, ok func() bool) error {
	deadline := time.Now().Add(limit)
	for !ok() {
		if time.Now().After(deadline) {
			return fmt.Errorf("%s after %s", what, limit)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
	return nil
}

// SinceKernelStart returns the seconds since the kernel started.
func SinceKernelStart() float64 {
	text, _ := os.ReadFile("/proc/uptime")
	first, _, _ := strings.Cut(string(text), " ")
	seconds, _ := strconv.ParseFloat(first, 64)
	return seconds
}
