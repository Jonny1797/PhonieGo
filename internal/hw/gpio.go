package hw

import (
	"context"
	"fmt"
	"log"
	"os"
	"syscall"
	"time"
	"unsafe"
)

// The GPIO character device, version 2 of its interface (Linux 5.10 and later).
const (
	gpioV2GetLine       = 0xc250b407 // GPIO_V2_GET_LINE_IOCTL
	gpioV2LineGetValues = 0xc010b40e // GPIO_V2_LINE_GET_VALUES_IOCTL
	gpioV2LineInput     = 1 << 2
	gpioV2LineBiasUp    = 1 << 8
	gpioPollEvery       = 10 * time.Millisecond
	// gpioStable is how many polls in a row must agree before a change counts.
	gpioStable = 3
)

type gpioLineAttribute struct {
	id  uint32
	pad uint32
	val uint64
}

type gpioLineConfigAttribute struct {
	attr gpioLineAttribute
	mask uint64
}

type gpioLineConfig struct {
	flags    uint64
	numAttrs uint32
	pad      [5]uint32
	attrs    [10]gpioLineConfigAttribute
}

type gpioLineRequest struct {
	offsets         [64]uint32
	consumer        [32]byte
	config          gpioLineConfig
	numLines        uint32
	eventBufferSize uint32
	pad             [5]uint32
	fd              int32
}

type gpioLineValues struct {
	bits uint64
	mask uint64
}

// GPIOButtons reads buttons on GPIO pins directly, without the kernel's
// gpio-keys overlay. A button connects its pin to ground; the pin is pulled up.
type GPIOButtons struct{ ch chan ButtonEvent }

func (b *GPIOButtons) Events() <-chan ButtonEvent { return b.ch }

// NewGPIOButtons watches the pins (name to BCM number) on a chip such as
// /dev/gpiochip0 until ctx ends. If the chip fails, it keeps trying. A button
// that is down at the start counts only after it was released once, so that a
// stuck or held button can't act at power-on.
func NewGPIOButtons(ctx context.Context, chip string, pins map[string]int) *GPIOButtons {
	b := &GPIOButtons{ch: make(chan ButtonEvent, 16)}
	if len(pins) == 0 {
		return b
	}
	go func() {
		last := ""
		for ctx.Err() == nil {
			if err := b.watch(ctx, chip, pins); err != nil && err.Error() != last {
				last = err.Error()
				log.Printf("buttons: %v (trying again)", err)
			}
			pause(ctx, readerRetry)
		}
	}()
	return b
}

func (b *GPIOButtons) watch(ctx context.Context, chip string, pins map[string]int) error {
	f, err := os.OpenFile(chip, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	var names []string
	var req gpioLineRequest
	for name, pin := range pins {
		req.offsets[len(names)] = uint32(pin)
		names = append(names, name)
	}
	req.numLines = uint32(len(names))
	copy(req.consumer[:], "phoniego")
	req.config.flags = gpioV2LineInput | gpioV2LineBiasUp
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), gpioV2GetLine, uintptr(unsafe.Pointer(&req))); e != 0 {
		return fmt.Errorf("request the pins of the buttons: %w", e)
	}
	lines := os.NewFile(uintptr(req.fd), "gpio lines")
	defer lines.Close()
	read := func() (uint64, error) {
		v := gpioLineValues{mask: 1<<len(names) - 1}
		if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, lines.Fd(), gpioV2LineGetValues, uintptr(unsafe.Pointer(&v))); e != 0 {
			return 0, e
		}
		// A pressed button pulls its pin low.
		return ^v.bits & v.mask, nil
	}
	state, err := read() // bit set: pressed, as reported
	if err != nil {
		return err
	}
	armed := ^uint64(0) &^ state // buttons that were seen released
	var candidate uint64 = state
	agree := 0
	for ctx.Err() == nil {
		pause(ctx, gpioPollEvery)
		now, err := read()
		if err != nil {
			return err
		}
		if now != candidate {
			candidate, agree = now, 0
			continue
		}
		if agree++; agree < gpioStable || now == state {
			continue
		}
		for i, name := range names {
			bit := uint64(1) << i
			if (now^state)&bit == 0 {
				continue
			}
			if now&bit == 0 && armed&bit == 0 {
				// The release of a button that was down at the start.
				armed |= bit
				continue
			}
			if armed&bit != 0 {
				select {
				case b.ch <- ButtonEvent{Name: name, Pressed: now&bit != 0}:
				case <-ctx.Done():
					return nil
				}
			}
		}
		state = now
	}
	return nil
}
