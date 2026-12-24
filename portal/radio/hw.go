// Low-level Linux hardware access without cgo: GPIO character device (v1 ABI),
// spidev and i2c-dev. Only what the Dreamcatcher radio needs.
package radio

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

func ioctl(fd uintptr, req uintptr, arg unsafe.Pointer) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(arg))
	if errno != 0 {
		return errno
	}
	return nil
}

func ioctlVal(fd uintptr, req uintptr, val uintptr) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, req, val)
	if errno != 0 {
		return errno
	}
	return nil
}

// ---- GPIO (linux/gpio.h, v1 line-handle ABI) ----

const (
	gpioHandleInput  = 1 << 0
	gpioHandleOutput = 1 << 1

	gpioGetLineHandle = 0xC16CB403 // _IOWR(0xB4, 0x03, struct gpiohandle_request) (364 bytes)
	gpioGetValues     = 0xC040B408 // _IOWR(0xB4, 0x08, struct gpiohandle_data)
	gpioSetValues     = 0xC040B409 // _IOWR(0xB4, 0x09, struct gpiohandle_data)
	gpioSetConfig     = 0xC054B40A // _IOWR(0xB4, 0x0A, struct gpiohandle_config) (84 bytes)
)

type gpioHandleRequest struct {
	LineOffsets   [64]uint32
	Flags         uint32
	DefaultValues [64]uint8
	ConsumerLabel [32]byte
	Lines         uint32
	Fd            int32
}

type gpioHandleConfig struct {
	Flags         uint32
	DefaultValues [64]uint8
	Padding       [4]uint32
}

type gpioData struct{ Values [64]uint8 }

// Line is one requested GPIO line.
type Line struct {
	fd     int
	offset uint32
	output bool
}

// Chip is an open /dev/gpiochipN.
type Chip struct{ f *os.File }

func OpenChip(path string) (*Chip, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	return &Chip{f: f}, nil
}

func (c *Chip) Close() error { return c.f.Close() }

// Request claims one line as input or output (with an initial value).
func (c *Chip) Request(offset uint32, output bool, value int, label string) (*Line, error) {
	var req gpioHandleRequest
	req.LineOffsets[0] = offset
	req.Lines = 1
	if output {
		req.Flags = gpioHandleOutput
		req.DefaultValues[0] = uint8(value & 1)
	} else {
		req.Flags = gpioHandleInput
	}
	copy(req.ConsumerLabel[:], label)
	if err := ioctl(c.f.Fd(), gpioGetLineHandle, unsafe.Pointer(&req)); err != nil {
		return nil, fmt.Errorf("gpio line %d: %w", offset, err)
	}
	return &Line{fd: int(req.Fd), offset: offset, output: output}, nil
}

func (l *Line) Get() (int, error) {
	var d gpioData
	if err := ioctl(uintptr(l.fd), gpioGetValues, unsafe.Pointer(&d)); err != nil {
		return 0, err
	}
	return int(d.Values[0]), nil
}

func (l *Line) Set(v int) error {
	var d gpioData
	d.Values[0] = uint8(v & 1)
	return ioctl(uintptr(l.fd), gpioSetValues, unsafe.Pointer(&d))
}

// SetDirection switches a line between input and output without releasing it.
func (l *Line) SetDirection(output bool, value int) error {
	if output == l.output {
		return nil
	}
	var cfg gpioHandleConfig
	if output {
		cfg.Flags = gpioHandleOutput
		cfg.DefaultValues[0] = uint8(value & 1)
	} else {
		cfg.Flags = gpioHandleInput
	}
	if err := ioctl(uintptr(l.fd), gpioSetConfig, unsafe.Pointer(&cfg)); err != nil {
		return err
	}
	l.output = output
	return nil
}

func (l *Line) Close() error { return syscall.Close(l.fd) }

// ---- spidev ----

const (
	spiIocMessage1 = 0x40206B00 // SPI_IOC_MESSAGE(1)
	spiIocWrMode   = 0x40016B01
	spiIocWrBits   = 0x40016B03
	spiIocWrSpeed  = 0x40046B04
)

type spiIocTransfer struct {
	TxBuf       uint64
	RxBuf       uint64
	Len         uint32
	SpeedHz     uint32
	DelayUsecs  uint16
	BitsPerWord uint8
	CsChange    uint8
	TxNbits     uint8
	RxNbits     uint8
	WordDelay   uint8
	Pad         uint8
}

type SPI struct {
	f     *os.File
	speed uint32
}

func OpenSPI(path string, speedHz uint32) (*SPI, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	mode, bits := uint8(0), uint8(8)
	if err := ioctl(f.Fd(), spiIocWrMode, unsafe.Pointer(&mode)); err != nil {
		f.Close()
		return nil, fmt.Errorf("spi mode: %w", err)
	}
	if err := ioctl(f.Fd(), spiIocWrBits, unsafe.Pointer(&bits)); err != nil {
		f.Close()
		return nil, fmt.Errorf("spi bits: %w", err)
	}
	if err := ioctl(f.Fd(), spiIocWrSpeed, unsafe.Pointer(&speedHz)); err != nil {
		f.Close()
		return nil, fmt.Errorf("spi speed: %w", err)
	}
	return &SPI{f: f, speed: speedHz}, nil
}

// Transfer clocks tx out and returns the bytes clocked in (same length).
func (s *SPI) Transfer(tx []byte) ([]byte, error) {
	if len(tx) == 0 {
		return nil, nil
	}
	rx := make([]byte, len(tx))
	t := spiIocTransfer{
		TxBuf:       uint64(uintptr(unsafe.Pointer(&tx[0]))),
		RxBuf:       uint64(uintptr(unsafe.Pointer(&rx[0]))),
		Len:         uint32(len(tx)),
		SpeedHz:     s.speed,
		BitsPerWord: 8,
	}
	err := ioctl(s.f.Fd(), spiIocMessage1, unsafe.Pointer(&t))
	runtime.KeepAlive(tx)
	runtime.KeepAlive(rx)
	return rx, err
}

func (s *SPI) Close() error { return s.f.Close() }

// ---- i2c-dev ----

const (
	i2cSlave = 0x0703
	i2cRdwr  = 0x0707
	i2cMRd   = 0x0001
)

type i2cMsg struct {
	Addr  uint16
	Flags uint16
	Len   uint16
	_     uint16
	Buf   uintptr
}

type i2cRdwrData struct {
	Msgs  uintptr
	Nmsgs uint32
}

type I2C struct {
	f    *os.File
	addr uint16
}

func OpenI2C(path string, addr uint16) (*I2C, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	if err := ioctlVal(f.Fd(), i2cSlave, uintptr(addr)); err != nil {
		f.Close()
		return nil, fmt.Errorf("i2c address 0x%02x: %w", addr, err)
	}
	return &I2C{f: f, addr: addr}, nil
}

// ReadReg reads one register with a repeated-start transaction.
func (d *I2C) ReadReg(reg byte) (byte, error) {
	w := []byte{reg}
	r := []byte{0}
	msgs := []i2cMsg{
		{Addr: d.addr, Len: 1, Buf: uintptr(unsafe.Pointer(&w[0]))},
		{Addr: d.addr, Flags: i2cMRd, Len: 1, Buf: uintptr(unsafe.Pointer(&r[0]))},
	}
	data := i2cRdwrData{Msgs: uintptr(unsafe.Pointer(&msgs[0])), Nmsgs: 2}
	err := ioctl(d.f.Fd(), i2cRdwr, unsafe.Pointer(&data))
	runtime.KeepAlive(w)
	runtime.KeepAlive(r)
	runtime.KeepAlive(msgs)
	return r[0], err
}

func (d *I2C) WriteReg(reg, val byte) error {
	_, err := d.f.Write([]byte{reg, val})
	return err
}

func (d *I2C) Close() error { return d.f.Close() }
