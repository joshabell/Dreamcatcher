// LNB bias-tee controller at I2C0 0x60 (TI TPS6523x-like register layout,
// inferred from the stock firmware; see usr/sbin/lnbctl).
package radio

import "fmt"

var LNBVolts = []float64{13, 13.4, 13.8, 14.2, 18, 18.6, 19.2, 19.8}

type LNB struct{ dev *I2C }

type LNBStatus struct {
	OK        bool    `json:"ok"`
	Error     string  `json:"error,omitempty"`
	On        bool    `json:"on"`
	Volts     float64 `json:"volts"`
	Tone      bool    `json:"tone"`
	Load      bool    `json:"load"`
	InRange   bool    `json:"in_range"`
	OverCurr  bool    `json:"over_current"`
	Thermal   bool    `json:"thermal"`
	Hot       bool    `json:"hot"`
	CtrlReg   byte    `json:"ctrl_reg"`
	StatusReg byte    `json:"status_reg"`
}

func (l *LNB) Status() LNBStatus {
	if l == nil || l.dev == nil {
		return LNBStatus{Error: "LNB controller not available"}
	}
	r0, err := l.dev.ReadReg(0x00)
	if err != nil {
		return LNBStatus{Error: err.Error()}
	}
	r2, err := l.dev.ReadReg(0x02)
	if err != nil {
		return LNBStatus{Error: err.Error()}
	}
	return LNBStatus{
		OK: true, CtrlReg: r0, StatusReg: r2,
		On: r0>>3&1 == 1, Volts: LNBVolts[r0&7], Tone: r0>>4&3 != 0,
		InRange: r2&1 == 1, Load: r2>>1&1 == 1, OverCurr: r2>>2&1 == 1,
		Thermal: r2>>3&1 == 1, Hot: r2>>6&1 == 1,
	}
}

// Set switches the output. volts must be one of LNBVolts when on.
func (l *LNB) Set(on bool, volts float64, tone bool) error {
	if l == nil || l.dev == nil {
		return fmt.Errorf("LNB controller not available")
	}
	val := byte(0x80)
	if on {
		sel := -1
		for i, v := range LNBVolts {
			if v == volts {
				sel = i
			}
		}
		if sel < 0 {
			return fmt.Errorf("unsupported LNB voltage %.1f V", volts)
		}
		val |= 0x08 | byte(sel)
		if tone {
			val |= 0x30
		}
	}
	return l.dev.WriteReg(0x00, val)
}
