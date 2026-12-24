// Semtech SX1280 driver (command interface per the SX1280/SX1281 datasheet).
package radio

import (
	"errors"
	"fmt"
	"time"
)

// SX1280 opcodes.
const (
	opGetStatus          = 0xC0
	opWriteRegister      = 0x18
	opReadRegister       = 0x19
	opWriteBuffer        = 0x1A
	opReadBuffer         = 0x1B
	opSetStandby         = 0x80
	opSetRx              = 0x82
	opSetTx              = 0x83
	opSetRfFrequency     = 0x86
	opSetPacketType      = 0x8A
	opSetModulationParms = 0x8B
	opSetPacketParams    = 0x8C
	opSetDioIrqParams    = 0x8D
	opSetTxParams        = 0x8E
	opSetBufferBaseAddr  = 0x8F
	opSetRegulatorMode   = 0x96
	opClearIrqStatus     = 0x97
	opGetIrqStatus       = 0x15
	opGetRxBufferStatus  = 0x17
	opGetPacketStatus    = 0x1D
	opGetRssiInst        = 0x1F
	opSetTxContinuousCW  = 0xD1
	opSetTxContPreamble  = 0xD2
	opSetAutoTx          = 0x98

	regFirmwareVersion = 0x0153

	irqTxDone      = 0x0001
	irqRxDone      = 0x0002
	irqHeaderError = 0x0020
	irqCrcError    = 0x0040
	irqTimeout     = 0x4000

	xtalHz = 52e6
)

// TXOpcodes are refused by the raw console unless transmit is enabled.
var TXOpcodes = map[byte]bool{opSetTx: true, opSetTxContinuousCW: true, opSetTxContPreamble: true, opSetAutoTx: true}

// LoRa parameter encodings.
var (
	LoRaBandwidths = map[int]byte{1600: 0x0A, 800: 0x18, 400: 0x26, 200: 0x34} // kHz (nominal) -> code
	LoRaBWHz       = map[int]float64{1600: 1625000, 800: 812500, 400: 406250, 200: 203125}
	LoRaCodingRate = map[string]byte{"4/5": 1, "4/6": 2, "4/7": 3, "4/8": 4, "4/5LI": 5, "4/6LI": 6, "4/8LI": 7}
)

type SX1280 struct {
	spi   *SPI
	busy  *Line
	reset *Line
}

func (r *SX1280) waitBusy(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		v, err := r.busy.Get()
		if err != nil {
			return err
		}
		if v == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("sx1280: BUSY stuck high")
		}
		time.Sleep(50 * time.Microsecond)
	}
}

// xfer waits for BUSY low and then clocks a full command frame.
func (r *SX1280) xfer(tx []byte) ([]byte, error) {
	if err := r.waitBusy(100 * time.Millisecond); err != nil {
		return nil, err
	}
	return r.spi.Transfer(tx)
}

// Raw sends opcode+params followed by n NOP bytes and returns everything
// clocked back (index 0 is the status byte returned during the opcode).
func (r *SX1280) Raw(op byte, params []byte, n int) ([]byte, error) {
	tx := append([]byte{op}, params...)
	tx = append(tx, make([]byte, n)...)
	return r.xfer(tx)
}

func (r *SX1280) cmd(op byte, params ...byte) error {
	_, err := r.xfer(append([]byte{op}, params...))
	return err
}

func (r *SX1280) Reset() error {
	if err := r.reset.Set(0); err != nil {
		return err
	}
	time.Sleep(2 * time.Millisecond)
	if err := r.reset.Set(1); err != nil {
		return err
	}
	time.Sleep(5 * time.Millisecond)
	return r.waitBusy(200 * time.Millisecond)
}

func (r *SX1280) Status() (byte, error) {
	rx, err := r.xfer([]byte{opGetStatus, 0})
	if err != nil {
		return 0, err
	}
	return rx[1], nil
}

func (r *SX1280) ReadRegisters(addr uint16, n int) ([]byte, error) {
	tx := append([]byte{opReadRegister, byte(addr >> 8), byte(addr), 0}, make([]byte, n)...)
	rx, err := r.xfer(tx)
	if err != nil {
		return nil, err
	}
	return rx[4:], nil
}

func (r *SX1280) WriteRegister(addr uint16, data ...byte) error {
	return r.cmd(opWriteRegister, append([]byte{byte(addr >> 8), byte(addr)}, data...)...)
}

func (r *SX1280) FirmwareVersion() (uint16, error) {
	b, err := r.ReadRegisters(regFirmwareVersion, 2)
	if err != nil {
		return 0, err
	}
	return uint16(b[0])<<8 | uint16(b[1]), nil
}

func (r *SX1280) Standby() error { return r.cmd(opSetStandby, 0x00) } // STDBY_RC

// Init puts the chip into a known LoRa standby state.
func (r *SX1280) Init() error {
	if err := r.Reset(); err != nil {
		return err
	}
	if err := r.Standby(); err != nil {
		return err
	}
	if err := r.cmd(opSetRegulatorMode, 0x00); err != nil { // LDO: safe on any board
		return err
	}
	if err := r.cmd(opSetPacketType, 0x01); err != nil { // LoRa
		return err
	}
	if err := r.cmd(opSetBufferBaseAddr, 0x80, 0x00); err != nil { // TX at 0x80, RX at 0x00
		return err
	}
	return r.cmd(opSetDioIrqParams, 0xFF, 0xFF, 0x00, irqRxDone|irqTxDone, 0, 0, 0, 0)
}

func (r *SX1280) SetFrequency(hz float64) error {
	if hz < 2.39e9 || hz > 2.51e9 {
		return fmt.Errorf("sx1280: %.3f MHz outside 2390-2510 MHz", hz/1e6)
	}
	f := uint32(hz * (1 << 18) / xtalHz)
	return r.cmd(opSetRfFrequency, byte(f>>16), byte(f>>8), byte(f))
}

// LoRaParams describes a LoRa configuration.
type LoRaParams struct {
	SF        int    `json:"sf"`
	BW        int    `json:"bw"` // 200, 400, 800 or 1600 (kHz nominal)
	CR        string `json:"cr"`
	Preamble  int    `json:"preamble"`
	CRC       bool   `json:"crc"`
	InvertIQ  bool   `json:"invert_iq"`
	Implicit  bool   `json:"implicit"`
	PayloadLn int    `json:"payload_len"` // implicit header only
}

func (p *LoRaParams) Validate() error {
	if p.SF < 5 || p.SF > 12 {
		return errors.New("SF must be 5-12")
	}
	if _, ok := LoRaBandwidths[p.BW]; !ok {
		return errors.New("bandwidth must be 200, 400, 800 or 1600 kHz")
	}
	if _, ok := LoRaCodingRate[p.CR]; !ok {
		return errors.New("coding rate must be 4/5, 4/6, 4/7, 4/8 or an LI variant")
	}
	if p.Preamble == 0 {
		p.Preamble = 8
	}
	if p.Preamble < 1 || p.Preamble > 65535 {
		return errors.New("preamble length out of range")
	}
	if p.Implicit && (p.PayloadLn < 1 || p.PayloadLn > 255) {
		return errors.New("implicit header needs a payload length of 1-255")
	}
	return nil
}

func preambleCode(n int) byte {
	// LoRa preamble = mantissa * 2^exponent, mantissa 1..15.
	exp := 0
	for n > 15 && exp < 15 {
		n = (n + 1) / 2
		exp++
	}
	return byte(exp<<4 | n)
}

// ConfigureLoRa applies modulation and packet parameters (chip must be in standby).
func (r *SX1280) ConfigureLoRa(p LoRaParams, payloadLen int) error {
	if err := r.cmd(opSetPacketType, 0x01); err != nil {
		return err
	}
	if err := r.cmd(opSetModulationParms, byte(p.SF<<4), LoRaBandwidths[p.BW], LoRaCodingRate[p.CR]); err != nil {
		return err
	}
	// Datasheet: SF-dependent value for register 0x925 after SetModulationParams.
	v := byte(0x32)
	switch {
	case p.SF <= 6:
		v = 0x1E
	case p.SF <= 8:
		v = 0x37
	}
	if err := r.WriteRegister(0x0925, v); err != nil {
		return err
	}
	hdr := byte(0x00) // explicit (variable length)
	if p.Implicit {
		hdr = 0x80
		payloadLen = p.PayloadLn
	}
	crc := byte(0x00)
	if p.CRC {
		crc = 0x20
	}
	iq := byte(0x40) // normal
	if p.InvertIQ {
		iq = 0x00
	}
	return r.cmd(opSetPacketParams, preambleCode(p.Preamble), hdr, byte(payloadLen), crc, iq, 0, 0)
}

// RxContinuous starts continuous reception.
func (r *SX1280) RxContinuous() error {
	if err := r.cmd(opClearIrqStatus, 0xFF, 0xFF); err != nil {
		return err
	}
	return r.cmd(opSetRx, 0x00, 0xFF, 0xFF)
}

// RSSI returns the instantaneous RSSI in dBm (chip must be in RX).
func (r *SX1280) RSSI() (float64, error) {
	rx, err := r.xfer([]byte{opGetRssiInst, 0, 0})
	if err != nil {
		return 0, err
	}
	return -float64(rx[2]) / 2, nil
}

func (r *SX1280) IRQ() (uint16, error) {
	rx, err := r.xfer([]byte{opGetIrqStatus, 0, 0, 0})
	if err != nil {
		return 0, err
	}
	return uint16(rx[2])<<8 | uint16(rx[3]), nil
}

func (r *SX1280) ClearIRQ() error { return r.cmd(opClearIrqStatus, 0xFF, 0xFF) }

// Packet is a received LoRa packet.
type Packet struct {
	Data   []byte  `json:"-"`
	Hex    string  `json:"hex"`
	Text   string  `json:"text"`
	Len    int     `json:"len"`
	RSSI   float64 `json:"rssi"`
	SNR    float64 `json:"snr"`
	CRCErr bool    `json:"crc_error"`
	Time   string  `json:"time"`
}

// ReadPacket fetches the last received payload and its RSSI/SNR.
func (r *SX1280) ReadPacket() (*Packet, error) {
	st, err := r.xfer([]byte{opGetRxBufferStatus, 0, 0, 0})
	if err != nil {
		return nil, err
	}
	n, ptr := int(st[2]), st[3]
	data := []byte{}
	if n > 0 {
		rx, err := r.xfer(append([]byte{opReadBuffer, ptr, 0}, make([]byte, n)...))
		if err != nil {
			return nil, err
		}
		data = rx[3:]
	}
	ps, err := r.xfer([]byte{opGetPacketStatus, 0, 0, 0, 0, 0, 0})
	if err != nil {
		return nil, err
	}
	return &Packet{Data: data, Len: n, RSSI: -float64(ps[2]) / 2, SNR: float64(int8(ps[3])) / 4}, nil
}

// Transmit sends one LoRa packet and waits for TxDone (chip in standby first).
func (r *SX1280) Transmit(p LoRaParams, payload []byte, powerDBm int, timeout time.Duration) error {
	if powerDBm < -18 || powerDBm > 13 {
		return errors.New("power must be -18..+13 dBm")
	}
	if len(payload) == 0 || len(payload) > 255 {
		return errors.New("payload must be 1-255 bytes")
	}
	if err := r.Standby(); err != nil {
		return err
	}
	if err := r.ConfigureLoRa(p, len(payload)); err != nil {
		return err
	}
	if err := r.cmd(opSetTxParams, byte(powerDBm+18), 0xE0); err != nil { // 20 us ramp
		return err
	}
	if err := r.cmd(opWriteBuffer, append([]byte{0x80}, payload...)...); err != nil {
		return err
	}
	if err := r.ClearIRQ(); err != nil {
		return err
	}
	// Timeout base 1 ms (0x02), count in ms.
	ms := uint16(timeout / time.Millisecond)
	if err := r.cmd(opSetTx, 0x02, byte(ms>>8), byte(ms)); err != nil {
		return err
	}
	deadline := time.Now().Add(timeout + 500*time.Millisecond)
	for time.Now().Before(deadline) {
		irq, err := r.IRQ()
		if err != nil {
			return err
		}
		if irq&irqTxDone != 0 {
			r.ClearIRQ()
			return nil
		}
		if irq&irqTimeout != 0 {
			r.ClearIRQ()
			return errors.New("transmit timed out")
		}
		time.Sleep(5 * time.Millisecond)
	}
	r.Standby()
	return errors.New("transmit did not complete")
}
