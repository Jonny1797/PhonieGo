package hw

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// SystemClock is the real clock.
type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now() }

// CommandPower switches the system off with a program such as poweroff.
type CommandPower struct{ Program string }

func (p CommandPower) Shutdown() error {
	if out, err := exec.Command(p.Program).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", p.Program, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// WaitForSoundCard waits until the ALSA card with this ID can play. Without
// the wait, MPD finds no output and only tries again seconds later.
func WaitForSoundCard(ctx context.Context, id string, limit time.Duration) error {
	deadline := time.Now().Add(limit)
	for {
		// /proc/asound/<ID> is a link to card0, whose player is pcmC0D0p.
		if card, err := os.Readlink(filepath.Join("/proc/asound", id)); err == nil {
			if _, err := os.Stat("/dev/snd/pcmC" + strings.TrimPrefix(card, "card") + "D0p"); err == nil {
				return nil
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("sound card %s not found after %s", id, limit)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}
