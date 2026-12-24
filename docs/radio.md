# The on-board radio

**Short answer:** the radio works under this OS, and the part numbers are
known. It is a **Semtech SX1280** 2.4 GHz LoRa transceiver behind a **Qorvo
RFFC5072** wideband mixer/synthesizer. Othernet published GPL source code
that drives both. Both chips answer on the board today. What it can't do: it
is **not an SDR**. It decodes only LoRa, FLRC, GFSK and BLE packets, in
channels at least 200 kHz wide. Narrowband signals such as Inmarsat STD-C,
APT/LRPT or ADS-B still need a USB RTL-SDR.

Othernet's satellite broadcast that this receiver was built for was
announced to end on 31 December 2024, and the company has since closed.
Nothing remains on the air for the original "LNB" use. Through the LNB
connector, the mixer and SX1280 still work as a power meter for an LNB's IF
(dish pointing). Whether v3.05, which has only that one connector, can also
work as a 2.4 GHz LoRa transceiver depends on the untraced direct path (see
open questions). See [backlog.md](backlog.md).

## Evidence

| Claim | How we know |
|---|---|
| SX1280 (not SX1281/LR11xx) | Stock `tuner.bin` contains the SX128x frequency formula (`f × 2^18 / 52 MHz`) and sends `18 09 25 xx`: WriteRegister to 0x0925, the SX1280 datasheet's SF-dependent fix-up. Othernet's Packet-Tester source uses Semtech's SX1280 driver. **On the board:** GetStatus → `0x40` (STDBY_RC), firmware register 0x0153 → `0xA9B5`. |
| RFFC5072 mixer | Packet-Tester ships `RFFC5072Lib` (HackRF's RFFC5071/5072 driver) with `REF_FREQ 52000000`. `tuner.bin` contains the same synthesizer maths (5.4 GHz LO max, 3.2 GHz VCO split, 31 registers). Othernet's forum names the RFFC5072. **On the board:** registers read back their RFFC507x power-on defaults (`0x00`=`0xBEFA`, `0x01`=`0x4064`, `0x1D`=`0x1000`). |
| Receive path | `tuner.bin` tunes the SX1280 to a fixed **2451 MHz** and sets the mixer LO to `|LNB IF − 2451 MHz|`. In direct mode (`d`) it skips the mixer. |
| One RF connector on v3.05 | This board has a single connector labelled **LNB**. The earlier v3.0 had two SMA ports, **LNB** (through the mixer) and **DIRECT** (SX1280 only, the port that could transmit), according to RTL-SDR.com's review. v3.05 has no DIRECT connector, yet the stock tuner still has a direct mode (`d`) that bypasses the mixer. So the direct path is either switched onto the LNB connector or left unconnected. That has not been traced. |
| TX power | Packet-Tester: `TX_OUTPUT_POWER 13`, range −18 to +13 dBm (SX1280 limits). |

You can repeat the board checks with `tools/radio-probe/`. Both programs only
read.

## Pins (gpiochip0 line = bank × 32 + pin)

These come from `main.cpp` in Othernet-Project/Dreamcatcher-Packet-Tester.
Our kernel numbers the lines the same way, and all of them are free.

| Signal | Line | Pin | Notes |
|---|---|---|---|
| SX1280 SPI | `/dev/spidev2.0` | PE0–PE3 | mode 0, Othernet used 8 MHz; chip select by spidev |
| SX1280 BUSY | 36 | PB4 | must be low before each command |
| SX1280 DIO1 | 35 | PB3 | IRQ (RxDone/TxDone/…) |
| SX1280 DIO2/DIO3 | — | — | not connected in Othernet's code |
| SX1280 NRESET | 115 | PD19 | active low |
| Mixer SDATA | 133 | PE5 | bidirectional 3-wire bus, bit-banged |
| Mixer SCLK | 134 | PE6 | |
| Mixer ENX | 135 | PE7 | active low |
| Mixer RESETX | 136 | PE8 | active low |
| "TX" LED | 101 | PD5 | |
| "Direct" LED | 116 | PD20 | Othernet lit it at start-up; it's only an LED |

No RF switch, PA or LNA control lines exist in Othernet's code. On v3.05
(one LNB connector) it is unknown how the stock direct mode reaches the
outside, if at all.

## What the radio can and cannot do

**SX1280, 2400–2500 MHz** (reached directly on the v3.0 DIRECT port; on v3.05, how 2.4 GHz gets in or out is untraced)
- LoRa: SF5–SF12, bandwidth 203/406/812/1625 kHz, CR 4/5–4/8. It is only
  compatible with other **2.4 GHz** LoRa devices. Sub-GHz LoRa uses 125/250/500
  kHz channels, which the SX1280 can't match even when the mixer moves the
  frequency.
- FLRC (up to 1.3 Mb/s), GFSK (125 kb/s–2 Mb/s), BLE 1 Mb/s packet format.
- Ranging: time-of-flight distance measurement against another SX1280.
- Instant RSSI reading (GetRssiInst), useful as a power meter.
- TX up to +13 dBm, if a transmit path exists on v3.05 (see open questions). In the US, 2.4 GHz use needs either a certified device
  (this board is not certified as an intentional radiator) or an amateur
  licence (2390–2450 MHz). Keep TX on a dummy load or a cable link until that
  is settled.

**Mixer (LNB port)**
- RFFC5072: 85–5400 MHz LO, mixer rated 30–6000 MHz. Othernet's software
  accepted LO settings from 40 MHz to 6 GHz.
- The port's on-board bias-tee powers an LNB at **13–19.8 V** only. Never
  connect anything to that port that can't take that voltage, and keep the
  bias-tee off (the default) otherwise.
- The input filtering on this port has not been traced. It was designed for
  950–2150 MHz LNB IF. Other input frequencies are untested.
- The combination is still a LoRa/FLRC/GFSK receiver at 2.451 GHz after
  mixing. It does **not** turn the board into an SDR: there is no I/Q output.

**Not possible with the on-board radio:** Inmarsat STD-C/Aero, NOAA/METEOR,
GOES HRIT, ADS-B, AIS, APRS (AFSK), FT8 reception, or any other narrowband or
non-LoRa signal. Use a USB RTL-SDR for those.

## Software status

- **Othernet-Project/Dreamcatcher-Packet-Tester** (GPL-2.0; the Semtech driver
  is Revised BSD, the HackRF mixer driver is GPL): LoRa chat between two
  boards at 2.4 GHz, SF12/BW 406 kHz/CR 4/5, IQ inverted, 13 dBm. It uses
  libsoc and an mbed shim, so it's the best reference for porting.
- **Othernet-Project/dreamcatcher-chat** (GPL-3.0): the later chat
  application, with a web UI and Armbian service.
- `tuner.bin`/`ondd` on the stock card are closed and were not carried over.
- Nothing drives the radio in this OS yet. The first backlog item is a small
  userspace driver. RadioLib (MIT) supports the SX1280 and has a Linux HAL,
  which is an alternative to porting the Semtech code.

## Open questions

- v3.05 has only the LNB connector. Does the SX1280's direct path reach it
  (RF switch or splitter), go to an unpopulated footprint, or go nowhere? This
  decides whether 2.4 GHz LoRa and transmit (A3–A7 in the backlog) work
  without board modification. A first test: receive a known 2.4 GHz LoRa
  signal in direct mode with an antenna on the LNB connector and the bias-tee
  **off**.
- Is anything on the board switched by the stock "direct mode" setting?
- What filtering and LNA sit on the LNB port, and the usable input range.
- What DIO1 interrupts look like under mainline (gpiod edge events on line 35).

## Sources

- Othernet-Project/Dreamcatcher-Packet-Tester: <https://github.com/Othernet-Project/Dreamcatcher-Packet-Tester>
- Othernet-Project/dreamcatcher-chat: <https://github.com/Othernet-Project/dreamcatcher-chat>
- RTL-SDR.com, Dreamcatcher 3 and LoRa chat: <https://www.rtl-sdr.com/outernet-dreamcatcher-3-sale-99-for-the-full-kit-testing-the-lora-chat-application/>
- RTL-SDR.com, Tech Minds LoRa chat: <https://www.rtl-sdr.com/tech-minds-lora-text-chat-with-two-othernet-dreamcatcher-boards/>
- Othernet forum, Dreamcatcher 3.05 end of life: <https://forums.othernet.is/t/dreamcatcher-3-05-end-of-life-49-clearance-price/7262>
- Othernet forum mirror, frequency specs: <https://dreamcatcher.tynet.eu/t/dreamcatcher-3-5-frequency-specs/6210>
- Othernet forum, status update and shutdown: <https://forums.othernet.is/t/othernet-short-term-and-long-term-status-update/7946>
- Wikipedia, Othernet: <https://en.wikipedia.org/wiki/Othernet>
- Semtech SX1280/SX1281 datasheet: <https://www.tme.eu/Document/1042f35a88b6ee421559d19923804032/SX128x.pdf>
- Stock firmware analysis: `tuner.bin` and `/usr/sbin/tuner` from `backup/` (see docs/stock-image-audit.md)
