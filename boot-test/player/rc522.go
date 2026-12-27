package main

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// Minimal MFRC-522 driver over spidev: just enough to read a card's UID.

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
	regTMode      = 0x2A
	regTPrescaler = 0x2B
	regTReloadHi  = 0x2C
	regTReloadLo  = 0x2D
	regVersion    = 0x37

	cmdIdle       = 0x00
	cmdTransceive = 0x0C
	cmdSoftReset  = 0x0F
)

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

type rc522 struct {
	f   *os.File
	err error // first SPI error
}

func (d *rc522) xfer(a, b byte) byte {
	tx, rx := [2]byte{a, b}, [2]byte{}
	t := spiTransfer{
		tx: uint64(uintptr(unsafe.Pointer(&tx))), rx: uint64(uintptr(unsafe.Pointer(&rx))),
		length: 2, speed: 1_000_000, bits: 8,
	}
	const spiIocMessage1 = 0x40206B00
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, d.f.Fd(), spiIocMessage1, uintptr(unsafe.Pointer(&t)))
	runtime.KeepAlive(&tx)
	runtime.KeepAlive(&rx)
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
		return fmt.Errorf("reader does not answer (version %#02x)", v)
	}
	d.write(regTMode, 0x80) // timer starts after sending: 25 ms timeout
	d.write(regTPrescaler, 0xA9)
	d.write(regTReloadHi, 0x03)
	d.write(regTReloadLo, 0xE8)
	d.write(regTxASK, 0x40)
	d.write(regMode, 0x3D)
	d.write(regTxControl, d.read(regTxControl)|0x03) // antenna on
	mark("reader-ready", fmt.Sprintf("version %#02x", v))
	return d.err
}

// transceive sends data (the last byte with lastBits bits, 0 = all 8) and returns the answer.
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

// uid wakes a card and runs anticollision. For 7-byte UIDs this returns the first
// part (starting with the 0x88 cascade tag), which is enough to prove a read.
func (d *rc522) uid() (string, error) {
	if ans, err := d.transceive([]byte{0x52}, 7); err != nil {
		return "", err
	} else if len(ans) != 2 {
		return "", errNoCard
	}
	d.write(regColl, 0x00)
	ans, err := d.transceive([]byte{0x93, 0x20}, 0)
	if err != nil {
		return "", err
	}
	if len(ans) != 5 || ans[0]^ans[1]^ans[2]^ans[3] != ans[4] {
		return "", fmt.Errorf("bad UID answer % x", ans)
	}
	return fmt.Sprintf("% x", ans[:4]), nil
}

func firstCard(dev string, limit time.Duration) (string, error) {
	deadline := time.Now().Add(limit)
	var f *os.File
	for {
		var err error
		if f, err = os.OpenFile(dev, os.O_RDWR, 0); err == nil {
			break
		}
		if time.Now().After(deadline) {
			return "", err
		}
		time.Sleep(10 * time.Millisecond)
	}
	defer f.Close()
	d := &rc522{f: f}
	if err := d.init(); err != nil {
		return "", err
	}
	last := errNoCard
	for time.Now().Before(deadline) {
		uid, err := d.uid()
		if err == nil {
			return uid, nil
		}
		if d.err != nil {
			return "", d.err
		}
		last = err
		time.Sleep(20 * time.Millisecond)
	}
	return "", last
}
