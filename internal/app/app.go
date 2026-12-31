// Package app starts MPD and wires the program together.
package app

import (
	"cmp"
	"context"
	_ "embed"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Jonny1797/PhonieGo/internal/box"
	"github.com/Jonny1797/PhonieGo/internal/hw"
	"github.com/Jonny1797/PhonieGo/internal/library"
	"github.com/Jonny1797/PhonieGo/internal/logbuf"
	"github.com/Jonny1797/PhonieGo/internal/mpd"
	"github.com/Jonny1797/PhonieGo/internal/remove"
	"github.com/Jonny1797/PhonieGo/internal/settings"
	"github.com/Jonny1797/PhonieGo/internal/store"
	"github.com/Jonny1797/PhonieGo/internal/update"
	"github.com/Jonny1797/PhonieGo/internal/upload"
	"github.com/Jonny1797/PhonieGo/internal/web"
)

// The sounds are FLAC, because the slim MPD on the box has no WAV decoder.

//go:embed startup.flac
var startupSound []byte

//go:embed shutdown.flac
var shutdownSound []byte

//go:embed error.flac
var errorSound []byte

// DefaultLogBytes is how much of the log the box keeps in memory.
const DefaultLogBytes = 256 << 10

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
	// SoundRoot is the folder that holds the sound card's /proc and /dev.
	// Empty: "/". Tests use another one.
	SoundRoot string
	// StartedFile is created once the startup sound plays, or won't. The rest
	// of the system waits for it. Empty: none.
	StartedFile string
	// NetworkManager turns on the real Wi-Fi radio, which keeps the logins in
	// <DataDir>/network. It is set by the environment, not a flag: after
	// "phoniego rollback", an older program starts with the same service.
	NetworkManager bool
	// GPIO is the GPIO chip that the buttons are read from, such as
	// /dev/gpiochip0. Empty: the buttons are simulated on the developer page
	// (only with a simulated reader).
	GPIO string
	// UsedPins are the GPIO pins that the HAT and the card reader use, which
	// buttons must not use: pin number to what uses it. Nil: those of the
	// tested box.
	UsedPins map[int]string
	// MinFreeMB is the space on the data partition that uploads leave free,
	// so that cards and resume positions can still be saved.
	MinFreeMB int
	// PowerOff is the program that switches the system off. Empty: a shutdown
	// is only recorded.
	PowerOff string
	// Program is the path of the running program, which tells whether the box
	// is installed and can be updated.
	Program string
	// ReleaseURL is where a check looks for the latest release. Empty:
	// update.DefaultBase.
	ReleaseURL string
	// StatusDir is the updater's folder of status, lock and output.
	StatusDir string
	// SystemdRun is the program that starts the updater outside the service,
	// and Systemctl the one that cancels it if it doesn't start.
	SystemdRun, Systemctl string
	// Log keeps the end of the log for the web UI. Run adds it to the
	// standard logger's output.
	Log *logbuf.Buffer
}

// soundCardTimeout ends the wait for a sound card that doesn't appear.
const soundCardTimeout = 30 * time.Second

// startupSoundTimeout ends the wait for the startup sound to be heard.
const startupSoundTimeout = 10 * time.Second

// Run starts MPD and the web server and blocks until ctx ends.
// ready is called with the address the web server listens on.
func Run(ctx context.Context, o Options, ready func(addr string)) error {
	programStart := hw.SinceKernelStart()
	if o.Log == nil {
		o.Log = logbuf.New(DefaultLogBytes)
	}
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
	mpdReady := hw.SinceKernelStart()
	evConn, err := dialRetry(socket)
	if err != nil {
		return err
	}
	defer evConn.Close()
	// started does what would delay the startup sound: it scans the music
	// folder and lets the rest of the system start.
	started := func() {
		if _, err := cmdConn.Do("update"); err != nil && ctx.Err() == nil {
			log.Printf("scan music folder: %v", err)
		}
		if o.StartedFile != "" {
			if err := os.WriteFile(o.StartedFile, nil, 0o644); err != nil {
				log.Print(err)
			}
		}
	}
	if o.SoundCard == "" {
		started()
	}

	usedPins := o.UsedPins
	if usedPins == nil {
		usedPins = DefaultUsedPins()
	}
	settingsPath := filepath.Join(o.DataDir, "settings.json")
	lastWorkingPath := filepath.Join(o.DataDir, "settings.last-working.json")
	cfg, cfgErr, ignored := settings.Load(settingsPath, lastWorkingPath, usedPins)
	if cfgErr != "" {
		log.Printf("settings: %s", cfgErr)
	}
	if !ignored.Empty() {
		log.Printf("settings: ignored, unknown to this version: %s", ignored)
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
		reader     hw.Reader
		clock      hw.Clock      = hw.SystemClock{}
		power      hw.Power      = &hw.SimPower{}
		simReader  *hw.SimReader // nil on a real box, like simClock
		buttons    hw.Buttons
		simButtons *hw.SimButtons
		simClock   *hw.SimClock
		simWifi    *hw.SimWifi // nil on a real box
		wifi       hw.Wifi
	)
	if o.SPI != "" {
		reader = hw.NewMFRC522(ctx, o.SPI)
	} else {
		simReader, simClock = hw.NewSimReader(), hw.NewSimClock(time.Now())
		reader, clock = simReader, simClock
		simWifi = hw.NewSimWifi(filepath.Join(o.DataDir, "wifi-simulated.json"))
		wifi = simWifi
	}
	if o.NetworkManager {
		wifi, simWifi = hw.NewNMWifi(ctx, filepath.Join(o.DataDir, "network")), nil
	}
	if o.GPIO != "" {
		pins := map[string]int{}
		for _, btn := range cfg.Buttons {
			pins[btn.Name] = btn.Pin
		}
		buttons = hw.NewGPIOButtons(ctx, o.GPIO, pins)
	} else {
		simButtons = hw.NewSimButtons()
		buttons = simButtons
	}
	if o.PowerOff != "" {
		power = hw.ProgramPower{Program: o.PowerOff}
	}
	waitForSound := func() {
		if o.SoundCard == "" {
			return
		}
		card := hw.SoundCard{ID: o.SoundCard, Root: cmp.Or(o.SoundRoot, "/")}
		if err := card.Wait(ctx, soundCardTimeout); err != nil {
			log.Print(err)
			started()
			return
		}
		if !cfg.StartupSound {
			started()
			return
		}
		cardReady := hw.SinceKernelStart()
		go func() {
			logStartupTime(ctx, card, programStart, mpdReady, cardReady)
			started()
		}()
	}
	installed := update.Installation(o.Program)
	software := &update.Manager{Installed: installed, StatusDir: o.StatusDir, ReleaseURL: o.ReleaseURL,
		Starter: update.SystemdRun{Program: o.SystemdRun, Systemctl: o.Systemctl, Exe: installed.Exe}}
	progress := software.Progress()
	lib := library.New(cmdConn)
	coverConn, err := dialRetry(socket)
	if err != nil {
		return err
	}
	defer coverConn.Close()
	lib.SetCoverConn(coverConn)
	b, err := box.New(box.Config{
		CardsFile:     filepath.Join(o.DataDir, "cards.json"),
		PositionsFile: filepath.Join(o.DataDir, "positions.json"),
		Settings:      cfg, SettingsError: cfgErr, SettingsIgnored: ignored, StartupSound: soundPath, ShutdownSound: shutdownPath, ErrorSound: errorPath,
		SettingsFile: settingsPath, LastWorkingSettingsFile: lastWorkingPath,
		MPD: cmdConn, MPDEvents: evConn,
		Library: lib, Reader: reader, Buttons: buttons, Clock: clock, Power: power, Wifi: wifi,
		HotspotName: hotspotName(), HotspotFile: filepath.Join(o.DataDir, "hotspot.json"),
		WaitForSound:   waitForSound,
		UpdaterRunning: software.Running,
		Update: box.UpdateState{Available: installed.Available, Version: installed.Version,
			Previous: progress.Previous, Operation: progress.Operation, Result: progress.Result},
	})
	if err != nil {
		return err
	}
	go b.Run()
	defer b.Close()
	software.OnChange = func(p update.Progress) { b.Do(func() { b.SetUpdateProgress(p) }) }
	software.Claim = b.ClaimUpdate
	go software.Watch(ctx)

	ln, err := net.Listen("tcp", o.Listen)
	if err != nil {
		return err
	}
	up := &upload.Uploader{
		MusicDir: o.MusicDir, TmpDir: filepath.Join(o.DataDir, "uploads"),
		MinFree: uint64(o.MinFreeMB) << 20, Rescan: lib.Rescan, Begin: b.UploadStarted,
	}
	// Leftovers of an upload that a restart or power cut interrupted.
	if err := up.Clean(); err != nil {
		return err
	}
	srv := &http.Server{Handler: web.Handler(b, lib, up, &remove.Remover{MusicDir: o.MusicDir}, simReader, simButtons, simClock, simWifi, o.Log, software)}
	go func() { <-ctx.Done(); srv.Close() }()
	ready(ln.Addr().String())
	if err := srv.Serve(ln); err != nil && ctx.Err() == nil {
		return err
	}
	return nil
}

// logStartupTime logs when the startup sound really plays, and when the
// program, MPD and the sound card were ready, in seconds since kernel start.
func logStartupTime(ctx context.Context, card hw.SoundCard, program, mpd, soundCard float64) {
	if err := card.WaitForSamples(ctx, startupSoundTimeout); err != nil {
		log.Printf("startup sound: %v", err)
		return
	}
	// install/boot-time.sh reads this line.
	log.Printf("startup sound playing %.2f s after kernel start (program %.2f, MPD %.2f, sound card %.2f)",
		hw.SinceKernelStart(), program, mpd, soundCard)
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

// DefaultUsedPins are the pins of the tested box that buttons must not use.
func DefaultUsedPins() map[int]string {
	return map[int]string{
		7: "the card reader's chip select", 8: "the amplifier's enable pin", 25: "the card reader's reset",
		9: "the card reader's SPI bus", 10: "the card reader's SPI bus", 11: "the card reader's SPI bus",
		18: "the sound of the HAT", 19: "the sound of the HAT", 20: "the sound of the HAT", 21: "the sound of the HAT",
	}
}

// ParseUsedPins reads "7=the chip select,8=the amplifier" into pins.
func ParseUsedPins(s string) (map[int]string, error) {
	m := map[int]string{}
	for _, part := range strings.Split(s, ",") {
		if part == "" {
			continue
		}
		pin, what, ok := strings.Cut(part, "=")
		n, err := strconv.Atoi(pin)
		if !ok || err != nil || what == "" {
			return nil, fmt.Errorf("%q is not PIN=WHAT", part)
		}
		m[n] = what
	}
	return m, nil
}

// hotspotName is the name of the box, which the install script sets as the
// host name.
func hotspotName() string {
	if name, err := os.Hostname(); err == nil && name != "" {
		return name
	}
	return "phoniego"
}
