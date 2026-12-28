// Command phoniego runs the box. Without the hardware flags it uses a simulated
// reader and a silent MPD (laptop mode). The install script sets them on a box.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/Jonny1797/PhonieGo/internal/app"
)

func main() {
	data := flag.String("data", "./data", "data folder")
	music := flag.String("music", "", "music folder (default: <data>/music)")
	listen := flag.String("listen", "127.0.0.1:8080", "address of the web server")
	mpdBin := flag.String("mpd", "mpd", "MPD binary")
	spi := flag.String("spi", "", "SPI device of the MFRC-522 card reader (default: simulated reader)")
	soundCard := flag.String("sound-card", "", "ALSA ID of the sound card (default: no sound)")
	gpio := flag.String("gpio", "", "GPIO chip of the buttons, such as /dev/gpiochip0 (default: simulated buttons)")
	usedPins := flag.String("used-pins", "", "GPIO pins that buttons must not use, as PIN=WHAT,PIN=WHAT (default: those of the tested box)")
	powerOff := flag.String("power-off", "", "program that switches the system off (default: none)")
	minFree := flag.Int("min-free-mb", 200, "space in MB that uploads leave free on the data partition")
	flag.Parse()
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
	err := app.Run(ctx, app.Options{DataDir: *data, MusicDir: *music, Listen: *listen, MPDBin: *mpdBin,
		SPI: *spi, GPIO: *gpio, UsedPins: used, SoundCard: *soundCard, PowerOff: *powerOff, MinFreeMB: *minFree},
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
