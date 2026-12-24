// SPDX-License-Identifier: GPL-2.0-or-later
//
// Qorvo RFFC5071/5072 mixer/synthesizer, bit-banged 3-wire bus.
//
// Register defaults, field layout and the synthesizer algorithm follow
// HackRF's rffc5071.c / rffc5071_regs.def (Copyright 2012 Michael Ossmann,
// Jared Boone; GPL-2.0-or-later), as reused by Othernet's
// Dreamcatcher-Packet-Tester. This file is therefore GPL-2.0-or-later.
package radio

import (
	"fmt"
	"time"
)

const (
	rffcNumRegs = 31
	rffcRefHz   = 52e6   // shared 52 MHz reference on the Dreamcatcher
	rffcLOMaxHz = 5400e6 // VCO maximum
	// Usable LO range per the RFFC5072 datasheet.
	RFFCMinLOHz = 85e6
	RFFCMaxLOHz = 4200e6
)

var rffcDefaults = [rffcNumRegs]uint16{
	0xbefa, 0x4064, 0x9055, 0x2d02, 0xacbf, 0xacbf, 0x0028, 0x0028,
	0xff00, 0x8220, 0x0202, 0x4800, 0x1a94, 0xd89d, 0x8900, 0x1e84,
	0x89d8, 0x9d00, 0x2a20, 0x0000, 0x0000, 0x0000, 0x0000, 0x4900,
	0x0281, 0xf00f, 0x0000, 0x0000, 0xc840, 0x1000, 0x0005,
}

type field struct{ reg, off, len uint }

var (
	fPLLCPL  = field{0x00, 0, 3}
	fP1VCOSL = field{0x0C, 0, 2}
	fP1PRESC = field{0x0C, 2, 2}
	fP1LODIV = field{0x0C, 4, 3}
	fP1N     = field{0x0C, 7, 9}
	fP1NMSB  = field{0x0D, 0, 16}
	fP1NLSB  = field{0x0E, 8, 8}
	fP2VCOSL = field{0x0F, 0, 2}
	fP2PRESC = field{0x0F, 2, 2}
	fP2LODIV = field{0x0F, 4, 3}
	fP2N     = field{0x0F, 7, 9}
	fP2NMSB  = field{0x10, 0, 16}
	fP2NLSB  = field{0x11, 8, 8}
	fENBL    = field{0x15, 14, 1}
	fSIPIN   = field{0x15, 15, 1}
	fGATE    = field{0x16, 1, 1}
)

type RFFC5072 struct {
	sdata, sclk, enx, resetx *Line
	regs                     [rffcNumRegs]uint16
	dirty                    uint32
	LOHz                     float64 // last programmed LO (actual)
	Enabled                  bool
}

func (m *RFFC5072) set(f field, v uint16) {
	mask := uint16((1<<f.len)-1) << f.off
	m.regs[f.reg] = m.regs[f.reg]&^mask | (v<<f.off)&mask
	m.dirty |= 1 << f.reg
}

func (m *RFFC5072) clk() {
	m.sclk.Set(1)
	m.sclk.Set(0)
}

func (m *RFFC5072) shiftOut(v uint32, bits int) {
	for i := bits - 1; i >= 0; i-- {
		m.sdata.Set(int(v>>uint(i)) & 1)
		m.clk()
	}
}

// writeReg sends a 9-bit header (dummy 0, write 0, 7-bit address) and 16 data bits.
func (m *RFFC5072) writeReg(r uint, v uint16) {
	m.sdata.SetDirection(true, 0)
	m.enx.Set(1)
	m.clk()
	m.clk()
	m.enx.Set(0)
	m.shiftOut(uint32(r&0x7f), 9)
	m.shiftOut(uint32(v), 16)
	m.enx.Set(1)
	m.clk()
}

// ReadReg reads one register (bus turnaround after the header).
func (m *RFFC5072) ReadReg(r uint) (uint16, error) {
	if err := m.sdata.SetDirection(true, 0); err != nil {
		return 0, err
	}
	m.enx.Set(1)
	m.clk()
	m.clk()
	m.enx.Set(0)
	m.shiftOut(0x80|uint32(r&0x7f), 9)
	if err := m.sdata.SetDirection(false, 0); err != nil {
		return 0, err
	}
	m.clk()
	var v uint16
	for i := 0; i < 16; i++ {
		m.sclk.Set(1)
		m.sclk.Set(0)
		b, err := m.sdata.Get()
		if err != nil {
			return 0, err
		}
		v = v<<1 | uint16(b&1)
	}
	m.enx.Set(1)
	m.clk()
	m.sdata.SetDirection(true, 0)
	return v, nil
}

// WriteReg writes a raw register value and updates the cached copy.
func (m *RFFC5072) WriteReg(r uint, v uint16) error {
	if r >= rffcNumRegs {
		return fmt.Errorf("register 0x%02x out of range", r)
	}
	m.regs[r] = v
	m.writeReg(r, v)
	m.dirty &^= 1 << r
	return nil
}

func (m *RFFC5072) commit() {
	for r := uint(0); r < rffcNumRegs; r++ {
		if m.dirty&(1<<r) != 0 {
			m.writeReg(r, m.regs[r])
		}
	}
	m.dirty = 0
}

// Setup resets the chip, loads defaults and selects 3-wire control (disabled).
func (m *RFFC5072) Setup() {
	m.resetx.Set(0)
	time.Sleep(10 * time.Millisecond)
	m.resetx.Set(1)
	time.Sleep(10 * time.Millisecond)
	m.regs = rffcDefaults
	m.dirty = 1<<rffcNumRegs - 1
	m.set(fP2N, 0)
	m.set(fP2LODIV, 0)
	m.set(fP2PRESC, 0)
	m.set(fP2VCOSL, 0)
	m.set(fSIPIN, 1) // ENBL/MODE via the serial bus, not pins
	m.set(fGATE, 1)
	m.set(fENBL, 0)
	m.commit()
	m.Enabled = false
}

// SetLO programs path 1 to the requested LO and enables the device.
// It returns the frequency actually synthesized.
func (m *RFFC5072) SetLO(hz float64) (float64, error) {
	if hz < RFFCMinLOHz || hz > RFFCMaxLOHz {
		return 0, fmt.Errorf("LO %.1f MHz outside %.0f-%.0f MHz", hz/1e6, RFFCMinLOHz/1e6, RFFCMaxLOHz/1e6)
	}
	m.set(fENBL, 0)
	m.commit()

	lo := uint64(hz)
	nLo := uint(0)
	for x := uint64(rffcLOMaxHz) / lo; x > 1 && nLo < 5; x >>= 1 {
		nLo++
	}
	lodiv := uint64(1) << nLo
	fvco := lodiv * lo
	fbkdiv := uint64(2)
	m.set(fPLLCPL, 2)
	if fvco > 3200e6 {
		fbkdiv = 4
		m.set(fPLLCPL, 3)
	}
	tmpN := (fvco << 29) / (fbkdiv * uint64(rffcRefHz))
	n := uint16(tmpN >> 29)
	nmsb := uint16(tmpN >> 13)
	nlsb := uint16(tmpN>>5) & 0xff
	actual := float64(uint64(rffcRefHz)*(tmpN>>5)*fbkdiv) / float64(lodiv*(1<<24))

	m.set(fP1LODIV, uint16(nLo))
	m.set(fP1N, n)
	m.set(fP1PRESC, uint16(fbkdiv>>1))
	m.set(fP1NMSB, nmsb)
	m.set(fP1NLSB, nlsb)
	m.commit()

	m.set(fENBL, 1)
	m.commit()
	m.LOHz = actual
	m.Enabled = true
	return actual, nil
}

func (m *RFFC5072) Disable() {
	m.set(fENBL, 0)
	m.commit()
	m.Enabled = false
}

// Regs returns the driver's cached copy of all registers.
func (m *RFFC5072) Regs() [rffcNumRegs]uint16 { return m.regs }
