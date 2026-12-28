// Package app starts MPD and wires the program together.
package app

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/Jonny1797/PhonieGo/internal/box"
	"github.com/Jonny1797/PhonieGo/internal/hw"
	"github.com/Jonny1797/PhonieGo/internal/library"
	"github.com/Jonny1797/PhonieGo/internal/mpd"
	"github.com/Jonny1797/PhonieGo/internal/settings"
	"github.com/Jonny1797/PhonieGo/internal/store"
	"github.com/Jonny1797/PhonieGo/internal/web"
)

// The sounds are FLAC, because the slim MPD on the box has no WAV decoder.

//go:embed startup.flac
var startupSound []byte

//go:embed shutdown.flac
var shutdownSound []byte

//go:embed error.flac
var errorSound []byte

// Options configure a run.
type Options struct {
	DataDir  string
	MusicDir string
	Listen   string
	MPDBin   string

	// SPI is the card reader's device. Empty: the reader and the clock are
	// simulated and operated on the developer page.
	SPI string
	// SoundCard is the ALSA ID of the sound card. Empty: MPD plays silently.
	SoundCard string
	// PowerOff is the program that switches the system off. Empty: a shutdown
	// is only recorded.
	PowerOff string
}

// soundCardTimeout ends the wait for a sound card that doesn't appear.
const soundCardTimeout = 30 * time.Second

// Run starts MPD and the web server and blocks until ctx ends.
// ready is called with the address the web server listens on.
func Run(ctx context.Context, o Options, ready func(addr string)) error {
	if err := os.MkdirAll(o.DataDir, 0o755); err != nil {
		return err
	}
	socket := filepath.Join(o.DataDir, "mpd.sock")
	mpdCmd, err := startMPD(ctx, o, socket)
	if err != nil {
		return err
	}
	defer func() { mpdCmd.Process.Kill(); mpdCmd.Wait() }()

	cmdConn, err := dialRetry(socket)
	if err != nil {
		return err
	}
	defer cmdConn.Close()
	evConn, err := dialRetry(socket)
	if err != nil {
		return err
	}
	defer evConn.Close()
	if _, err := cmdConn.Do("update"); err != nil {
		return fmt.Errorf("scan music folder: %w", err)
	}

	settingsPath := filepath.Join(o.DataDir, "settings.json")
	lastWorkingPath := filepath.Join(o.DataDir, "settings.last-working.json")
	cfg, cfgErr := settings.Load(settingsPath, lastWorkingPath)
	if cfgErr != "" {
		log.Printf("settings: %s", cfgErr)
	}
	soundPath := filepath.Join(o.DataDir, "startup.flac")
	if err := store.WriteFileAtomic(soundPath, startupSound); err != nil {
		return err
	}
	shutdownPath := filepath.Join(o.DataDir, "shutdown.flac")
	if err := store.WriteFileAtomic(shutdownPath, shutdownSound); err != nil {
		return err
	}

	errorPath := filepath.Join(o.DataDir, "error.flac")
	if err := store.WriteFileAtomic(errorPath, errorSound); err != nil {
		return err
	}

	var (
		reader    hw.Reader
		clock     hw.Clock      = hw.SystemClock{}
		power     hw.Power      = &hw.SimPower{}
		simReader *hw.SimReader // nil on a real box, like simClock
		simClock  *hw.SimClock
	)
	if o.SPI != "" {
		reader = hw.NewMFRC522(ctx, o.SPI)
	} else {
		simReader, simClock = hw.NewSimReader(), hw.NewSimClock(time.Now())
		reader, clock = simReader, simClock
	}
	if o.PowerOff != "" {
		power = hw.ProgramPower{Program: o.PowerOff}
	}
	waitForSound := func() {
		if o.SoundCard == "" {
			return
		}
		if err := hw.WaitForSoundCard(ctx, o.SoundCard, soundCardTimeout); err != nil {
			log.Print(err)
		}
	}
	lib := library.New(cmdConn)
	b, err := box.New(box.Config{
		CardsFile:     filepath.Join(o.DataDir, "cards.json"),
		PositionsFile: filepath.Join(o.DataDir, "positions.json"),
		Settings:      cfg, SettingsError: cfgErr, StartupSound: soundPath, ShutdownSound: shutdownPath, ErrorSound: errorPath,
		SettingsFile: settingsPath, LastWorkingSettingsFile: lastWorkingPath,
		MPD: cmdConn, MPDEvents: evConn,
		Library: lib, Reader: reader, Buttons: hw.NewSimButtons(), Clock: clock, Power: power,
		WaitForSound: waitForSound,
	})
	if err != nil {
		return err
	}
	go b.Run()
	defer b.Close()

	ln, err := net.Listen("tcp", o.Listen)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: web.Handler(b, lib, simReader, simClock)}
	go func() { <-ctx.Done(); srv.Close() }()
	ready(ln.Addr().String())
	if err := srv.Serve(ln); err != nil && ctx.Err() == nil {
		return err
	}
	return nil
}

func startMPD(ctx context.Context, o Options, socket string) (*exec.Cmd, error) {
	dbDir := filepath.Join(o.DataDir, "mpd")
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		return nil, err
	}
	os.Remove(socket)
	output := `type "null"
	name "silent"`
	if o.SoundCard != "" {
		output = `type "alsa"
	name "box"
	device ` + mpd.Quote("plughw:CARD="+o.SoundCard)
	}
	// MPD listens on a unix socket only: no TCP port is configured. It gets no
	// state_file: after a power cut it would resume the old music by itself.
	// The timeout (20 days, in seconds) keeps MPD from dropping our connection
	// after its usual minute without a command.
	conf := fmt.Sprintf(`connection_timeout "1728000"
music_directory %s
db_file %s
pid_file %s
bind_to_address %s
audio_output {
	%s
	mixer_type "software"
}
`, mpd.Quote(o.MusicDir), mpd.Quote(filepath.Join(dbDir, "database")),
		mpd.Quote(filepath.Join(dbDir, "pid")), mpd.Quote(socket), output)
	confPath := filepath.Join(dbDir, "mpd.conf")
	if err := os.WriteFile(confPath, []byte(conf), 0o644); err != nil {
		return nil, err
	}
	// The slim MPD has no syslog, so without --stderr it refuses to start.
	cmd := exec.Command(o.MPDBin, "--no-daemon", "--stderr", confPath)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start mpd: %w", err)
	}
	return cmd, nil
}

func dialRetry(socket string) (*mpd.Client, error) {
	var err error
	for i := 0; i < 100; i++ {
		var c *mpd.Client
		if c, err = mpd.Dial(socket); err == nil {
			return c, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil, fmt.Errorf("mpd not reachable: %w", err)
}
