// Command phoniego runs the box. For now it always uses a simulated reader
// and a silent MPD (laptop mode).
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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := app.Run(ctx, app.Options{DataDir: *data, MusicDir: *music, Listen: *listen, MPDBin: *mpdBin, Silent: true},
		func(addr string) { fmt.Printf("listening on http://%s (developer page: /dev)\n", addr) })
	if err != nil {
		log.Fatal(err)
	}
}
