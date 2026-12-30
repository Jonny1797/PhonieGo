package hw

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

const (
	// pollEvery is the pause between two looks for a card.
	pollEvery = 100 * time.Millisecond
	// missesUntilLifted is how many looks in a row must fail before a card
	// counts as lifted: single reads fail now and then.
	missesUntilLifted = 3
	// readerRetry is the pause before a failed reader is set up again.
	readerRetry = time.Second
	// deviceWait is how long the SPI device may be missing before that is
	// reported: it appears only after the program starts.
	deviceWait = 10 * time.Second
)

// MFRC522 is the real card reader, connected over SPI. Its reset pin must be
// held high by the system.
type MFRC522 struct {
	dev    string
	ch     chan CardEvent
	card   string // card on the reader, empty if none
	misses int
}

// NewMFRC522 starts watching the reader at an SPI device such as
// /dev/spidev0.0 until ctx ends. If the reader fails, it keeps trying.
func NewMFRC522(ctx context.Context, dev string) *MFRC522 {
	r := &MFRC522{dev: dev, ch: make(chan CardEvent, 16)}
	go func() {
		last := ""
		for ctx.Err() == nil {
			if err := r.watch(ctx); err != nil && err.Error() != last {
				last = err.Error()
				log.Printf("card reader: %v (trying again)", err)
			}
			pause(ctx, readerRetry)
		}
	}()
	return r
}

func (r *MFRC522) Events() <-chan CardEvent { return r.ch }

func pause(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// watch sets the reader up and reports cards until the reader fails.
func (r *MFRC522) watch(ctx context.Context) error {
	f, err := openDevice(ctx, r.dev)
	if err != nil {
		return err
	}
	defer f.Close()
	c := &rc522{f: f}
	if err := c.init(); err != nil {
		return err
	}
	for ctx.Err() == nil {
		id, err := c.readID()
		if c.err != nil {
			return c.err
		}
		// A reader that lost power for a moment comes back with its antenna off.
		if c.read(regTxControl)&antennaOn != antennaOn {
			return errors.New("the reader was reset")
		}
		if err != nil {
			id = ""
		}
		r.seen(ctx, id)
		pause(ctx, pollEvery)
	}
	return nil
}

// seen takes the result of one look, empty for no card.
func (r *MFRC522) seen(ctx context.Context, id string) {
	if id == r.card {
		r.misses = 0
		return
	}
	if id == "" {
		if r.misses++; r.misses < missesUntilLifted {
			return
		}
	}
	r.misses = 0
	if r.card != "" {
		r.send(ctx, CardEvent{ID: r.card, Present: false})
	}
	r.card = id
	if id != "" {
		r.send(ctx, CardEvent{ID: id, Present: true})
	}
}

func (r *MFRC522) send(ctx context.Context, ev CardEvent) {
	select {
	case r.ch <- ev:
	case <-ctx.Done():
	}
}

func openDevice(ctx context.Context, dev string) (*os.File, error) {
	deadline := time.Now().Add(deviceWait)
	for {
		f, err := os.OpenFile(dev, os.O_RDWR, 0)
		if err == nil || time.Now().After(deadline) || ctx.Err() != nil {
			return f, err
		}
		pause(ctx, 10*time.Millisecond)
	}
}

// Registers and commands from the MFRC522 data sheet.
const (
	regCommand    = 0x01
	regComIrq     = 0x04
	regError      = 0x06
	regFIFOData   = 0x09
	regFIFOLevel  = 0x0A
	regBitFraming = 0x0D
	regColl       = 0x0E
	regMode       = 0x11
	regTxControl  = 0x14
	regTxASK      = 0x15
	regRFCfg      = 0x26
	regTMode      = 0x2A
	regTPrescaler = 0x2B
	regTReloadHi  = 0x2C
	regTReloadLo  = 0x2D
	regVersion    = 0x37

	cmdIdle       = 0x00
	cmdTransceive = 0x0C
	cmdSoftReset  = 0x0F

	antennaOn = 0x03
	// gain38dB is one step above the default of 33 dB, which lost cards lying
	// on the tested box. 43 and 48 dB were worse than 38 (issue #77).
	gain38dB = 0x58
)

// Commands to cards from ISO 14443-3.
const (
	cardWakeUp     = 0x52
	cardHalt       = 0x50
	cardCascadeTag = 0x88 // first byte of an ID part if more parts follow
	cardIncomplete = 0x04 // bit in the answer to a select: more parts follow
)

// cardSelect are the commands for up to three parts of an ID.
var cardSelect = []byte{0x93, 0x95, 0x97}

var errNoCard = errors.New("no card")

// spiTransfer mirrors struct spi_ioc_transfer.
type spiTransfer struct {
	tx, rx         uint64
	length, speed  uint32
	delay          uint16
	bits, csChange uint8
	txN, rxN       uint8
	wordDelay, pad uint8
}

// rc522 talks to the chip.
type rc522 struct {
	f   *os.File
	err error // first SPI error
}

func (d *rc522) xfer(a, b byte) byte {
	tx, rx := new([2]byte), new([2]byte)
	tx[0], tx[1] = a, b
	// The kernel gets the addresses as plain numbers, so pin the buffers.
	var pin runtime.Pinner
	pin.Pin(tx)
	pin.Pin(rx)
	defer pin.Unpin()
	t := spiTransfer{
		tx: uint64(uintptr(unsafe.Pointer(tx))), rx: uint64(uintptr(unsafe.Pointer(rx))),
		length: 2, speed: 1_000_000, bits: 8,
	}
	const spiIocMessage1 = 0x40206B00
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, d.f.Fd(), spiIocMessage1, uintptr(unsafe.Pointer(&t)))
	if e != 0 && d.err == nil {
		d.err = fmt.Errorf("spi: %w", e)
	}
	return rx[1]
}

func (d *rc522) write(reg, v byte)  { d.xfer(reg<<1, v) }
func (d *rc522) read(reg byte) byte { return d.xfer(reg<<1|0x80, 0) }

func (d *rc522) init() error {
	d.write(regCommand, cmdSoftReset)
	time.Sleep(50 * time.Millisecond)
	v := d.read(regVersion)
	if d.err != nil {
		return d.err
	}
	if v == 0x00 || v == 0xFF {
		return fmt.Errorf("the reader does not answer (version %#02x)", v)
	}
	d.write(regTMode, 0x80) // the timer starts after sending: 25 ms timeout
	d.write(regTPrescaler, 0xA9)
	d.write(regTReloadHi, 0x03)
	d.write(regTReloadLo, 0xE8)
	d.write(regTxASK, 0x40)
	d.write(regMode, 0x3D)
	d.write(regRFCfg, gain38dB)
	d.write(regTxControl, d.read(regTxControl)|antennaOn)
	return d.err
}

// transceive sends data (the last byte with lastBits bits, 0 = all 8) and
// returns the answer.
func (d *rc522) transceive(data []byte, lastBits byte) ([]byte, error) {
	d.write(regCommand, cmdIdle)
	d.write(regComIrq, 0x7F)
	d.write(regFIFOLevel, 0x80)
	for _, b := range data {
		d.write(regFIFOData, b)
	}
	d.write(regBitFraming, lastBits)
	d.write(regCommand, cmdTransceive)
	d.write(regBitFraming, lastBits|0x80)
	deadline := time.Now().Add(50 * time.Millisecond)
	for {
		irq := d.read(regComIrq)
		if d.err != nil {
			return nil, d.err
		}
		if irq&0x30 != 0 { // received, or idle
			break
		}
		if irq&0x01 != 0 || time.Now().After(deadline) {
			return nil, errNoCard
		}
		time.Sleep(time.Millisecond)
	}
	if e := d.read(regError); e&0x1B != 0 {
		return nil, fmt.Errorf("reader error %#02x", e)
	}
	ans := make([]byte, d.read(regFIFOLevel))
	for i := range ans {
		ans[i] = d.read(regFIFOData)
	}
	return ans, d.err
}

// readID returns the full ID (4, 7 or 10 bytes) of the card on the reader, in
// upper-case hex. It leaves the card halted, so that the next wake-up finds it
// again.
func (d *rc522) readID() (string, error) {
	ans, err := d.transceive([]byte{cardWakeUp}, 7)
	if err != nil {
		return "", err
	}
	if len(ans) != 2 {
		return "", errNoCard
	}
	d.write(regColl, 0x00) // report two cards at once as an error
	var id []byte
	for _, sel := range cardSelect {
		part, err := d.transceive([]byte{sel, 0x20}, 0)
		if err != nil {
			return "", err
		}
		if len(part) != 5 || part[0]^part[1]^part[2]^part[3] != part[4] {
			return "", fmt.Errorf("bad ID answer % x", part)
		}
		sak, err := d.transceive(withCRC(append([]byte{sel, 0x70}, part...)), 0)
		if err != nil {
			return "", err
		}
		if len(sak) != 3 || string(withCRC(sak[:1:1])) != string(sak) {
			return "", fmt.Errorf("bad select answer % x", sak)
		}
		if sak[0]&cardIncomplete == 0 {
			id = append(id, part[:4]...)
			// A halted card doesn't answer, so there is no result to check.
			d.transceive(withCRC([]byte{cardHalt, 0}), 0)
			return fmt.Sprintf("%X", id), d.err
		}
		if part[0] != cardCascadeTag {
			return "", fmt.Errorf("bad ID part % x", part)
		}
		id = append(id, part[1:4]...)
	}
	return "", errors.New("the card's ID doesn't end")
}

// withCRC appends the checksum CRC_A of ISO 14443-3.
func withCRC(b []byte) []byte {
	crc := uint16(0x6363)
	for _, v := range b {
		v ^= byte(crc)
		v ^= v << 4
		crc = crc>>8 ^ uint16(v)<<8 ^ uint16(v)<<3 ^ uint16(v)>>4
	}
	return append(b, byte(crc), byte(crc>>8))
}
