# Running

## On a laptop

Needs `mpd`. The reader and clock are simulated, and MPD is silent.

```sh
go run ./cmd/phoniego -data ./data -music ./music
```

Open the printed address plus `/dev` to place and lift simulated cards. The simulated clock only moves with `POST /dev/clock`.

## On a box

- `install/install.sh` sets a box up, see [Installing a box](../install.md).
- `install/deploy.sh <user>@<box>` copies a local build to an installed box.
- `install/boot-time.sh <user>@<box>` measures the time to the startup sound over several cold boots, see [Boot time](../boot-time.md). It needs someone at the box.
- The flags `-spi`, `-sound-card` and `-power-off` turn on the real hardware. Without `-spi`, the reader and clock are simulated and `/dev` exists.
