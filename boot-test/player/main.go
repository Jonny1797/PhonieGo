// Throwaway boot test: plays the startup sound through MPD and reads one card,
// logging each milestone in seconds since kernel start.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	logMu sync.Mutex
	lines strings.Builder // written to disk at the end: the root filesystem may still be read-only
)

// sinceKernel reads CLOCK_MONOTONIC, which starts at about 0 when the kernel does.
func sinceKernel() float64 {
	var ts syscall.Timespec
	syscall.Syscall(syscall.SYS_CLOCK_GETTIME, 1, uintptr(unsafe.Pointer(&ts)), 0)
	return float64(ts.Sec) + float64(ts.Nsec)/1e9
}

func mark(name, detail string) {
	t := sinceKernel()
	logMu.Lock()
	defer logMu.Unlock()
	line := fmt.Sprintf("%.3f\t%s\t%s\n", t, name, detail)
	os.Stdout.WriteString(line)
	lines.WriteString(line)
}

// soundCard is the ALSA card id created by the max98357a overlay.
const soundCard = "MAX98357A"

type mpd struct {
	c net.Conn
	r *bufio.Reader
}

func dialMPD(path string, limit time.Duration) (*mpd, error) {
	deadline := time.Now().Add(limit)
	for {
		c, err := net.Dial("unix", path)
		if err == nil {
			m := &mpd{c, bufio.NewReader(c)}
			c.SetDeadline(time.Now().Add(limit))
			hello, err := m.r.ReadString('\n')
			if err == nil && strings.HasPrefix(hello, "OK MPD") {
				return m, nil
			}
			c.Close()
			return nil, fmt.Errorf("bad greeting %q: %v", hello, err)
		}
		if time.Now().After(deadline) {
			return nil, err
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (m *mpd) cmd(s string) error {
	if _, err := fmt.Fprintln(m.c, s); err != nil {
		return err
	}
	for {
		l, err := m.r.ReadString('\n')
		if err != nil {
			return err
		}
		if l == "OK\n" {
			return nil
		}
		if strings.HasPrefix(l, "ACK") {
			return fmt.Errorf("%s: %s", s, strings.TrimSpace(l))
		}
	}
}

// waitPCM waits until the sound card has really played samples: state RUNNING
// and hw_ptr above 0, not just an accepted "play" command.
func waitPCM(limit time.Duration) error {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		files, _ := filepath.Glob("/proc/asound/card*/pcm*p/sub*/status")
		for _, f := range files {
			b, _ := os.ReadFile(f)
			if !strings.Contains(string(b), "RUNNING") {
				continue
			}
			for _, l := range strings.Split(string(b), "\n") {
				k, v, ok := strings.Cut(l, ":")
				if ok && strings.TrimSpace(k) == "hw_ptr" && strings.TrimSpace(v) != "0" {
					return nil
				}
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	return fmt.Errorf("no running PCM after %s", limit)
}

// waitCard waits for the sound card, because MPD delays its retry by several
// seconds if the output is missing when playback starts.
func waitCard(limit time.Duration) error {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if _, err := os.Stat("/proc/asound/" + soundCard); err == nil {
			if n, _ := filepath.Glob("/dev/snd/pcmC*D0p"); len(n) > 0 {
				return nil
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	return fmt.Errorf("sound card %s not found after %s", soundCard, limit)
}

func saveLog(path string, limit time.Duration) error {
	boot, _ := os.ReadFile("/proc/sys/kernel/random/boot_id")
	text := fmt.Sprintf("# boot %s\n%s", strings.TrimSpace(string(boot)), lines.String())
	deadline := time.Now().Add(limit)
	for {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err == nil {
			_, err = f.WriteString(text)
			if err == nil {
				err = f.Sync()
			}
			f.Close()
			return err
		}
		if time.Now().After(deadline) {
			return err
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func startupSound(socket, sound string) error {
	m, err := dialMPD(socket, 60*time.Second)
	if err != nil {
		return err
	}
	mark("mpd-ready", "")
	if err := waitCard(30 * time.Second); err != nil {
		return err
	}
	mark("soundcard-ready", "")
	for _, c := range []string{"clear", fmt.Sprintf("add %q", sound), "play"} {
		if err := m.cmd(c); err != nil {
			return err
		}
	}
	mark("play-sent", "")
	if err := waitPCM(20 * time.Second); err != nil {
		return err
	}
	mark("sound-running", "")
	return nil
}

func main() {
	socket := flag.String("socket", "/run/mpd/socket", "MPD socket")
	sound := flag.String("sound", "file:///opt/boot-test/startup.mp3", "startup sound URI")
	spi := flag.String("spi", "/dev/spidev0.0", "card reader SPI device")
	out := flag.String("log", "", "append the milestones to this file as well")
	flag.Parse()

	mark("go-start", "")

	failed := false
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if err := startupSound(*socket, *sound); err != nil {
			mark("sound-error", err.Error())
			failed = true
		}
	}()
	go func() {
		defer wg.Done()
		uid, err := firstCard(*spi, 60*time.Second)
		if err != nil {
			mark("card-error", err.Error())
			return
		}
		mark("card-read", uid)
	}()
	wg.Wait()
	if *out != "" {
		if err := saveLog(*out, 30*time.Second); err != nil {
			fmt.Fprintln(os.Stderr, "log:", err)
			failed = true
		}
	}
	if failed {
		os.Exit(1)
	}
}
