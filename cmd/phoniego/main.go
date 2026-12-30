// Command phoniego runs the box. Without the hardware flags it uses a simulated
// reader and a silent MPD (laptop mode). The install script sets them on a box.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/Jonny1797/PhonieGo/internal/app"
	"github.com/Jonny1797/PhonieGo/internal/logbuf"
	"github.com/Jonny1797/PhonieGo/internal/update"
)

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "update" || os.Args[1] == "rollback") {
		manage(os.Args[1], os.Args[2:])
		return
	}
	data := flag.String("data", "./data", "data folder")
	music := flag.String("music", "", "music folder (default: <data>/music)")
	listen := flag.String("listen", "127.0.0.1:8080", "address of the web server")
	mpdBin := flag.String("mpd", "mpd", "MPD binary")
	spi := flag.String("spi", "", "SPI device of the MFRC-522 card reader (default: simulated reader)")
	soundCard := flag.String("sound-card", "", "ALSA ID of the sound card (default: no sound)")
	soundRoot := flag.String("sound-root", "/", "folder that holds the /proc and /dev of the sound card (for tests)")
	gpio := flag.String("gpio", "", "GPIO chip of the buttons, such as /dev/gpiochip0 (default: simulated buttons)")
	usedPins := flag.String("used-pins", "", "GPIO pins that buttons must not use, as PIN=WHAT,PIN=WHAT (default: those of the tested box)")
	powerOff := flag.String("power-off", "", "program that switches the system off (default: none)")
	minFree := flag.Int("min-free-mb", 200, "space in MB that uploads leave free on the data partition")
	logBytes := flag.Int("log-bytes", app.DefaultLogBytes, "size of the log that is kept in memory for download")
	releaseURL := flag.String("release-url", "", "where checking for updates looks (default: the GitHub releases)")
	statusDir := flag.String("status-dir", update.DefaultStatusDir, "where the updater keeps progress, lock and output")
	systemdRun := flag.String("systemd-run", "systemd-run", "program that starts the updater outside the service")
	systemctl := flag.String("systemctl", "systemctl", "program that cancels an updater that doesn't start")
	flag.Parse()
	exe, err := os.Executable()
	if err != nil {
		log.Printf("updating is unavailable: %v", err)
	}
	logs := logbuf.New(*logBytes)
	log.SetOutput(io.MultiWriter(os.Stderr, logs))
	if *music == "" {
		*music = filepath.Join(*data, "music")
	}
	abs := func(p *string) {
		if a, err := filepath.Abs(*p); err == nil {
			*p = a
		}
	}
	abs(data)
	abs(music)
	abs(statusDir) // the updater starts in another folder
	if err := os.MkdirAll(*music, 0o755); err != nil {
		log.Fatal(err)
	}
	var used map[int]string
	if *usedPins != "" {
		var err error
		if used, err = app.ParseUsedPins(*usedPins); err != nil {
			log.Fatalf("-used-pins: %v", err)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = app.Run(ctx, app.Options{DataDir: *data, MusicDir: *music, Listen: *listen, MPDBin: *mpdBin,
		SPI: *spi, GPIO: *gpio, UsedPins: used, SoundCard: *soundCard, SoundRoot: *soundRoot,
		// Not a flag: the service of a newer version must also start an older program.
		StartedFile:    os.Getenv("PHONIEGO_STARTED_FILE"),
		NetworkManager: os.Getenv("PHONIEGO_WIFI") == "networkmanager",
		PowerOff:       *powerOff, MinFreeMB: *minFree, Log: logs,
		Program: exe, ReleaseURL: *releaseURL, StatusDir: *statusDir, SystemdRun: *systemdRun, Systemctl: *systemctl},
		func(addr string) {
			note := ""
			if *spi == "" {
				note = " (developer page: /dev)"
			}
			fmt.Printf("listening on http://%s%s\n", addr, note)
		})
	if err != nil {
		log.Fatal(err)
	}
}

// manage runs "phoniego update" and "phoniego rollback" on an installed box.
func manage(command string, args []string) {
	fs := flag.NewFlagSet(command, flag.ExitOnError)
	c := update.Config{Out: os.Stdout}
	fs.StringVar(&c.Dir, "dir", "/opt/phoniego", "program folder")
	fs.StringVar(&c.Service, "service", "phoniego", "systemd service")
	fs.StringVar(&c.Systemctl, "systemctl", "systemctl", "systemctl program")
	fs.StringVar(&c.HealthURL, "health-url", "", "page that must answer when the program runs (default: http://127.0.0.1/)")
	fs.DurationVar(&c.HealthWait, "health-wait", 0, "how long the program may take to start (default 20s)")
	fs.DurationVar(&c.Stable, "stable", 0, "how long it must keep running (default 5s)")
	fs.StringVar(&c.Apt, "apt", "apt-get", "apt-get program")
	fs.StringVar(&c.Mount, "mount", "mount", "mount program")
	fs.StringVar(&c.ProcMounts, "proc-mounts", "/proc/mounts", "list of mounts")
	fs.StringVar(&c.StatusDir, "status-dir", update.DefaultStatusDir, "where progress, lock and output are kept")
	fs.StringVar(&c.Request, "request", "", "set by the web UI: names the request that started this run")
	if command == "update" {
		fs.StringVar(&c.Version, "version", "", "release to install, such as v1.2.3 (default: the latest)")
		fs.StringVar(&c.BaseURL, "url", "", "where the release files are (default: the GitHub releases)")
		fs.BoolVar(&c.OSUpdates, "os-updates", false, "also run the OS updates, which cannot be undone")
	}
	fs.Parse(args)
	var err error
	if command == "update" {
		err = update.Update(c)
	} else {
		err = update.Rollback(c)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "phoniego "+command+":", err)
		os.Exit(1)
	}
}
