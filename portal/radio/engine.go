// Engine owns the radio hardware and runs one job at a time.
package radio

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// GPIO lines (gpiochip0 = bank*32 + pin), from Othernet's Packet-Tester.
const (
	lineBusy   = 36  // PB4
	lineNReset = 115 // PD19
	lineSData  = 133 // PE5
	lineSClk   = 134 // PE6
	lineENX    = 135 // PE7
	lineResetX = 136 // PE8

	// MixedRxHz is where the SX1280 listens behind the mixer (stock tuner.bin).
	MixedRxHz = 2451e6
)

// Event is pushed to web clients.
type Event struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

type Info struct {
	SX1280OK  bool   `json:"sx1280_ok"`
	SX1280FW  string `json:"sx1280_fw"`
	SX1280Err string `json:"sx1280_error,omitempty"`
	RFFCOK    bool   `json:"rffc_ok"`
	RFFCErr   string `json:"rffc_error,omitempty"`
}

type Engine struct {
	mu     sync.Mutex // serialises hardware access
	sx     *SX1280
	mix    *RFFC5072
	LNB    *LNB
	info   Info
	emit   func(Event)
	jobMu  sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
	state  string
	detail any
	lora   LoRaParams
	tuned  Tune
}

// Tune is where the radio is listening.
type Tune struct {
	Mode    string  `json:"mode"`     // "mixed" (via LNB connector + mixer) or "direct"
	FreqMHz float64 `json:"freq_mhz"` // input frequency at the connector
	LOMHz   float64 `json:"lo_mhz"`   // mixer LO actually programmed (mixed mode)
	RxMHz   float64 `json:"rx_mhz"`   // SX1280 frequency
}

func Open(emit func(Event)) *Engine {
	e := &Engine{emit: emit, state: "idle"}
	chip, err := OpenChip("/dev/gpiochip0")
	if err != nil {
		e.info.SX1280Err = err.Error()
		e.info.RFFCErr = err.Error()
	} else {
		e.openSX(chip)
		e.openMixer(chip)
	}
	if d, err := OpenI2C("/dev/i2c-0", 0x60); err == nil {
		e.LNB = &LNB{dev: d}
	}
	return e
}

func (e *Engine) openSX(chip *Chip) {
	fail := func(err error) { e.info.SX1280Err = err.Error() }
	spi, err := OpenSPI("/dev/spidev2.0", 8000000)
	if err != nil {
		fail(err)
		return
	}
	busy, err := chip.Request(lineBusy, false, 0, "dc-busy")
	if err != nil {
		fail(err)
		return
	}
	rst, err := chip.Request(lineNReset, true, 1, "dc-nreset")
	if err != nil {
		fail(err)
		return
	}
	e.sx = &SX1280{spi: spi, busy: busy, reset: rst}
	if err := e.sx.Init(); err != nil {
		fail(err)
		return
	}
	fw, err := e.sx.FirmwareVersion()
	if err != nil {
		fail(err)
		return
	}
	e.info.SX1280FW = fmt.Sprintf("0x%04X", fw)
	e.info.SX1280OK = fw != 0 && fw != 0xFFFF
	if !e.info.SX1280OK {
		e.info.SX1280Err = "no response on SPI2"
	}
}

func (e *Engine) openMixer(chip *Chip) {
	var lines [4]*Line
	for i, spec := range []struct {
		off uint32
		val int
	}{{lineSData, 0}, {lineSClk, 0}, {lineENX, 1}, {lineResetX, 1}} {
		l, err := chip.Request(spec.off, true, spec.val, "dc-rffc")
		if err != nil {
			e.info.RFFCErr = err.Error()
			return
		}
		lines[i] = l
	}
	e.mix = &RFFC5072{sdata: lines[0], sclk: lines[1], enx: lines[2], resetx: lines[3]}
	e.mix.Setup()
	// Register 0x01 (XO) must read back its default after setup.
	v, err := e.mix.ReadReg(0x01)
	switch {
	case err != nil:
		e.info.RFFCErr = err.Error()
	case v != rffcDefaults[1]:
		e.info.RFFCErr = fmt.Sprintf("unexpected readback 0x%04x", v)
	default:
		e.info.RFFCOK = true
	}
}

func (e *Engine) Info() Info { return e.info }

func (e *Engine) State() map[string]any {
	e.jobMu.Lock()
	defer e.jobMu.Unlock()
	return map[string]any{"state": e.state, "detail": e.detail, "tune": e.tuned, "lora": e.lora}
}

func (e *Engine) setState(s string, d any) {
	e.jobMu.Lock()
	e.state, e.detail = s, d
	e.jobMu.Unlock()
	e.emit(Event{"state", e.State()})
}

func (e *Engine) ready() error {
	if e.sx == nil || !e.info.SX1280OK {
		return errors.New("SX1280 not available: " + e.info.SX1280Err)
	}
	return nil
}

// cancelJob stops the running job goroutine (hardware state untouched).
func (e *Engine) cancelJob() {
	e.jobMu.Lock()
	cancel, done := e.cancel, e.done
	e.cancel, e.done = nil, nil
	e.jobMu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}

// Stop cancels the running job and leaves the radio in standby, mixer off.
func (e *Engine) Stop() {
	e.cancelJob()
	e.mu.Lock()
	if e.sx != nil {
		e.sx.Standby()
	}
	if e.mix != nil && e.mix.Enabled {
		e.mix.Disable()
	}
	e.mu.Unlock()
	e.setState("idle", nil)
}

func (e *Engine) start(state string, detail any, job func(ctx context.Context)) {
	e.cancelJob()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	e.jobMu.Lock()
	e.cancel, e.done = cancel, done
	e.jobMu.Unlock()
	e.setState(state, detail)
	go func() {
		defer close(done)
		job(ctx)
	}()
}

// tune points the receiver at freqMHz (caller holds e.mu, chip in standby).
func (e *Engine) tune(mode string, freqMHz float64) (Tune, error) {
	t := Tune{Mode: mode, FreqMHz: freqMHz}
	switch mode {
	case "direct":
		if e.mix != nil && e.mix.Enabled {
			e.mix.Disable()
		}
		t.RxMHz = freqMHz
		return t, e.sx.SetFrequency(freqMHz * 1e6)
	case "mixed":
		if e.mix == nil || !e.info.RFFCOK {
			return t, errors.New("mixer not available")
		}
		lo := math.Abs(MixedRxHz - freqMHz*1e6)
		actual, err := e.mix.SetLO(lo)
		if err != nil {
			return t, err
		}
		t.LOMHz = actual / 1e6
		// Correct the SX1280 for the LO quantisation error.
		rx := MixedRxHz
		if freqMHz*1e6 < MixedRxHz {
			rx = freqMHz*1e6 + actual
		} else {
			rx = freqMHz*1e6 - actual
		}
		t.RxMHz = rx / 1e6
		return t, e.sx.SetFrequency(rx)
	}
	return t, errors.New(`mode must be "mixed" or "direct"`)
}

// meterParams is used for RSSI work: widest LoRa bandwidth.
var meterParams = LoRaParams{SF: 7, BW: 1600, CR: "4/5", Preamble: 8}

func (e *Engine) rssiAvg(n int) (float64, error) {
	sum := 0.0 // average in linear power
	for i := 0; i < n; i++ {
		v, err := e.sx.RSSI()
		if err != nil {
			return 0, err
		}
		sum += math.Pow(10, v/10)
		time.Sleep(time.Millisecond)
	}
	return 10 * math.Log10(sum/float64(n)), nil
}

// Meter continuously reports RSSI at one frequency (dish pointing).
func (e *Engine) Meter(mode string, freqMHz float64) error {
	if err := e.ready(); err != nil {
		return err
	}
	e.Stop()
	e.mu.Lock()
	err := e.sx.Standby()
	if err == nil {
		err = e.sx.ConfigureLoRa(meterParams, 255)
	}
	var t Tune
	if err == nil {
		t, err = e.tune(mode, freqMHz)
	}
	if err == nil {
		err = e.sx.RxContinuous()
	}
	e.mu.Unlock()
	if err != nil {
		e.Stop()
		return err
	}
	e.jobMu.Lock()
	e.tuned = t
	e.jobMu.Unlock()
	e.start("meter", t, func(ctx context.Context) {
		tick := time.NewTicker(150 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				e.mu.Lock()
				v, err := e.rssiAvg(8)
				e.mu.Unlock()
				if err != nil {
					e.emit(Event{"log", "meter: " + err.Error()})
					return
				}
				e.emit(Event{"rssi", map[string]any{"dbm": math.Round(v*10) / 10, "freq_mhz": freqMHz}})
			}
		}
	})
	return nil
}

type SweepReq struct {
	Mode       string  `json:"mode"`
	StartMHz   float64 `json:"start_mhz"`
	StopMHz    float64 `json:"stop_mhz"`
	StepMHz    float64 `json:"step_mhz"`
	Average    int     `json:"average"`
	Continuous bool    `json:"continuous"`
}

func (e *Engine) Sweep(q SweepReq) error {
	if err := e.ready(); err != nil {
		return err
	}
	if q.StepMHz <= 0 || q.StopMHz <= q.StartMHz {
		return errors.New("need start < stop and a positive step")
	}
	n := int((q.StopMHz-q.StartMHz)/q.StepMHz) + 1
	if n > 2000 {
		return errors.New("too many points (max 2000)")
	}
	if q.Average < 1 {
		q.Average = 4
	}
	if q.Average > 64 {
		q.Average = 64
	}
	e.Stop()
	e.mu.Lock()
	err := e.sx.Standby()
	if err == nil {
		err = e.sx.ConfigureLoRa(meterParams, 255)
	}
	e.mu.Unlock()
	if err != nil {
		return err
	}
	e.start("sweep", q, func(ctx context.Context) {
		for pass := 0; ; pass++ {
			freqs := make([]float64, 0, n)
			vals := make([]float64, 0, n)
			for i := 0; i < n; i++ {
				if ctx.Err() != nil {
					return
				}
				f := q.StartMHz + float64(i)*q.StepMHz
				e.mu.Lock()
				e.sx.Standby()
				_, err := e.tune(q.Mode, f)
				if err == nil {
					err = e.sx.RxContinuous()
				}
				var v float64
				if err == nil {
					time.Sleep(2 * time.Millisecond) // PLL settle
					v, err = e.rssiAvg(q.Average)
				}
				e.mu.Unlock()
				if err != nil {
					e.emit(Event{"log", fmt.Sprintf("sweep stopped at %.1f MHz: %v", f, err)})
					go e.Stop()
					return
				}
				freqs = append(freqs, f)
				vals = append(vals, math.Round(v*10)/10)
				if i%20 == 19 || i == n-1 {
					e.emit(Event{"sweep", map[string]any{"freqs": freqs, "dbm": vals, "complete": i == n-1, "pass": pass}})
				}
			}
			if !q.Continuous {
				go e.Stop()
				return
			}
		}
	})
	return nil
}

type RxReq struct {
	Mode    string     `json:"mode"`
	FreqMHz float64    `json:"freq_mhz"`
	LoRa    LoRaParams `json:"lora"`
}

func printable(b []byte) string {
	if !utf8.Valid(b) {
		var sb strings.Builder
		for _, c := range b {
			if c >= 32 && c < 127 {
				sb.WriteByte(c)
			} else {
				sb.WriteByte('.')
			}
		}
		return sb.String()
	}
	return string(b)
}

// LoRaRx listens continuously and emits every packet.
func (e *Engine) LoRaRx(q RxReq) error {
	if err := e.ready(); err != nil {
		return err
	}
	if err := q.LoRa.Validate(); err != nil {
		return err
	}
	e.Stop()
	e.mu.Lock()
	err := e.sx.Standby()
	if err == nil {
		err = e.sx.ConfigureLoRa(q.LoRa, 255)
	}
	var t Tune
	if err == nil {
		t, err = e.tune(q.Mode, q.FreqMHz)
	}
	if err == nil {
		err = e.sx.RxContinuous()
	}
	e.mu.Unlock()
	if err != nil {
		e.Stop()
		return err
	}
	e.jobMu.Lock()
	e.tuned, e.lora = t, q.LoRa
	e.jobMu.Unlock()
	e.start("lora-rx", q, func(ctx context.Context) {
		tick := time.NewTicker(20 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			e.mu.Lock()
			irq, err := e.sx.IRQ()
			var p *Packet
			if err == nil && irq&(irqRxDone|irqCrcError|irqHeaderError) != 0 {
				if irq&irqRxDone != 0 {
					p, err = e.sx.ReadPacket()
					if p != nil {
						p.CRCErr = irq&irqCrcError != 0
					}
				} else {
					e.emit(Event{"log", "LoRa header error (packet lost)"})
				}
				e.sx.ClearIRQ()
			}
			e.mu.Unlock()
			if err != nil {
				e.emit(Event{"log", "rx: " + err.Error()})
				return
			}
			if p != nil {
				p.Hex = hex.EncodeToString(p.Data)
				p.Text = printable(p.Data)
				p.Time = time.Now().Format("15:04:05")
				e.emit(Event{"packet", p})
			}
		}
	})
	return nil
}

type TxReq struct {
	Mode     string     `json:"mode"`
	FreqMHz  float64    `json:"freq_mhz"`
	LoRa     LoRaParams `json:"lora"`
	Text     string     `json:"text"`
	Hex      string     `json:"hex"`
	PowerDBm int        `json:"power_dbm"`
}

// LoRaTx sends one packet. Callers enforce the transmit policy.
func (e *Engine) LoRaTx(q TxReq) error {
	if err := e.ready(); err != nil {
		return err
	}
	if err := q.LoRa.Validate(); err != nil {
		return err
	}
	payload := []byte(q.Text)
	if q.Hex != "" {
		b, err := hex.DecodeString(strings.ReplaceAll(q.Hex, " ", ""))
		if err != nil {
			return errors.New("bad hex payload")
		}
		payload = b
	}
	if q.Mode == "mixed" {
		return errors.New("transmit only in direct mode (the mixer path is receive-only)")
	}
	prev := e.State()
	e.Stop()
	e.mu.Lock()
	err := e.sx.Standby()
	if err == nil {
		_, err = e.tune("direct", q.FreqMHz)
	}
	if err == nil {
		e.setStateLocked("lora-tx")
		err = e.sx.Transmit(q.LoRa, payload, q.PowerDBm, 3*time.Second)
	}
	e.sx.Standby()
	e.mu.Unlock()
	e.setState("idle", nil)
	if err == nil {
		e.emit(Event{"log", fmt.Sprintf("sent %d bytes at %.3f MHz, %d dBm", len(payload), q.FreqMHz, q.PowerDBm)})
	}
	if prev["state"] == "lora-rx" {
		if rq, ok := prev["detail"].(RxReq); ok {
			if rerr := e.LoRaRx(rq); rerr != nil {
				e.emit(Event{"log", "could not resume receive: " + rerr.Error()})
			}
		}
	}
	return err
}

func (e *Engine) setStateLocked(s string) {
	e.jobMu.Lock()
	e.state = s
	e.jobMu.Unlock()
	go e.emit(Event{"state", map[string]any{"state": s}})
}

// RawSX sends a raw SX1280 command (expert console).
func (e *Engine) RawSX(op byte, params []byte, n int) ([]byte, error) {
	if err := e.ready(); err != nil {
		return nil, err
	}
	if n < 0 || n > 64 || len(params) > 64 {
		return nil, errors.New("at most 64 parameter and 64 response bytes")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.sx.Raw(op, params, n)
}

// MixerRegs reads all 31 mixer registers from the chip.
func (e *Engine) MixerRegs() ([]uint16, error) {
	if e.mix == nil {
		return nil, errors.New("mixer not available")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]uint16, rffcNumRegs)
	for r := range out {
		v, err := e.mix.ReadReg(uint(r))
		if err != nil {
			return nil, err
		}
		out[r] = v
	}
	return out, nil
}

func (e *Engine) MixerWrite(reg uint, val uint16) error {
	if e.mix == nil {
		return errors.New("mixer not available")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.mix.WriteReg(reg, val)
}
