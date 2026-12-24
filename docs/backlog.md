# Project backlog

Possible projects for the Dreamcatcher with this OS, grouped by which radio
they use. Prices are rough estimates in US dollars as of late 2026; check
before buying. Effort: **S** about a weekend, **M** a few weekends, **L**
open-ended.

Everything stays internal-only: nothing here feeds outside networks unless
you decide otherwise.

## A. Using the on-board radio (SX1280 + RFFC5072)

See [radio.md](radio.md) for what the radio can and cannot do.

> **v3.05 caveat:** this board has only the **LNB** connector. The v3.0
> board's DIRECT port, the direct 2.4 GHz path that could transmit, has no
> connector here. A2 works through the LNB connector as designed. A3–A7 need
> 2.4 GHz in or out, so they depend on what A1's tests find out about the
> direct path. If it doesn't reach the connector, they need a board
> modification (tapping the SX1280 side of the mixer) or a second radio.

### A1. Radio driver and `dcradio` tool (prerequisite) · M
A userspace driver for the SX1280 (SPI2, BUSY, DIO1 edge events, reset) and
the RFFC5072 (bit-banged 3-wire bus), plus a CLI to configure LoRa, send and
receive packets, read RSSI and set the mixer LO. Port Othernet's GPL
Packet-Tester code, or use RadioLib (MIT) with its Linux HAL. Package it in
Buildroot. Start from the read-only probes in `tools/radio-probe/`. Include
a test of the stock "direct" (mixer bypass) mode: does a 2.4 GHz signal on
the LNB connector reach the SX1280 with the bias-tee off?
- **Extra hardware:** none for receive-only bring-up. A 2.4 GHz SMA antenna
  or an attenuator and dummy load for TX tests (about $5–15).

### A2. Ku-band dish pointing meter · M
Use your Avenger PLL312S-2 LNB on the LNB port, powered by the on-board
bias-tee. Sweep the mixer LO across the 950–1450 MHz IF and read SX1280 RSSI
at each step. That gives a coarse transponder power plot and a "peak the
dish" readout over SSH or a small web page. This is the main on-board way to
use your LNB, now that Othernet's broadcast is off.
- **Extra hardware:** offset Ku dish (60–80 cm, often free used), LNB
  mount, RG-6 coax, F-to-SMA adapter ($5) if the board port is SMA, a clear
  view of the southern sky.
- **Caveats:** RSSI bins are about 200 kHz–1.6 MHz wide. This is a power
  meter, not a spectrum analyzer. Coverage depends on the untraced LNB-port
  filter.

### A3. 2.4 GHz LoRa link between two nodes · S–M
Point-to-point text and telemetry: board-to-board chat (like Othernet's chat
application), or a sensor link to a cheap SX1280 board.
- **Extra hardware:** 2.4 GHz antenna (about $5–10) plus an adapter for
  the LNB connector, if the direct-path test in A1 passes.
  A second node: another Dreamcatcher, or an SX1280 board such as a LilyGO
  T3-S3 SX1280 (about $25–35) or an Ebyte E28 module with a microcontroller.
- **Caveats:** US legality. Run at low power into dummy loads, or hold an
  amateur licence and stay in 2390–2450 MHz.

### A4. Meshtastic node on 2.4 GHz · M
Meshtastic has a 2.4 GHz region (LORA_24) for SX128x radios, and
`meshtasticd` runs on Linux with SPI radios. Check that `meshtasticd`
supports the SX1280 and can be cross-built for armhf, then add a config for
our pins (CS spidev2.0, BUSY 36, IRQ 35, RESET 115).
- **Extra hardware:** 2.4 GHz antenna. At least one other 2.4 GHz
  Meshtastic node (for example a LilyGO T3-S3 SX1280 PA, about $30–40).
- **Caveats:** it only talks to other 2.4 GHz nodes. The common
  915 MHz Meshtastic mesh is incompatible because the radio and bandwidths
  differ.

### A5. SX1280 ranging · M
The SX1280 measures distance to another SX1280 by time of flight, with
metre-level accuracy outdoors. You could build a distance logger or a
"where is the other node" experiment.
- **Extra hardware:** a second SX1280 device and two 2.4 GHz antennas.

### A6. 2.4 GHz LoRa satellite reception · L
A few CubeSats carry SX1280 2.4 GHz LoRa payloads. Thingsat on Stork-1 is
one, and TinyGS tracks them. Receive their packets with pass prediction and
Doppler-aware tuning.
- **Extra hardware:** directional 2.4 GHz antenna (helix or patch, 10–14
  dBi, about $30–80), a 2.4 GHz LNA (about $20–40), and optionally a manual
  or rotator mount.
- **Caveats:** check TinyGS's satellite list for active 2.4 GHz LoRa
  satellites first. There are very few, and the payoff may be small.

### A7. BLE / 2.4 GHz packet listener · S–M
The SX1280 has a BLE packet mode. Listen on the advertising channels and log
nearby beacons and sensors (for example temperature tags), or receive simple
GFSK and FLRC links.
- **Extra hardware:** 2.4 GHz antenna.

## B. Using a USB RTL-SDR on the host port

The board acts as a headless receiver: `rtl_tcp` (already in the image,
off by default) streams to your PC, or a small decoder runs on the board.
Base kit for all of these: **RTL-SDR Blog V4** (about $40), which has a
software-switchable 4.5 V bias-tee for active antennas.

### B1. Inmarsat STD-C EGC (maritime safety broadcasts) · M
Your original goal. You receive about 1537–1545 MHz from Inmarsat 4-F3
(98° W) over the Americas. Decode with Scytale-C or SatDump on the PC via
`rtl_tcp`.
- **Extra hardware:** RTL-SDR V4. An L-band patch antenna with built-in LNA
  and filter, powered from the RTL-SDR bias-tee (about $40–60). A view
  toward the satellite.

### B2. Inmarsat Aero / ACARS · M
The same hardware as B1. Decode aircraft messages on Inmarsat's L-band
channels with JAERO on the PC.
- **Extra hardware:** same as B1.

### B3. GOES HRIT/EMWIN weather imagery · M–L
Geostationary weather images and text at 1694.1 MHz (GOES-East and
GOES-West are both visible from the US). The board records or streams, and
SatDump or goestools decodes. goestools may also run on the board.
- **Extra hardware:** RTL-SDR V4, a 1.2 m grid or 1 m dish with a 1.7 GHz
  feed (about $80–150), and a GOES LNA with filter such as the Nooelec
  SAWbird+ GOES (about $40).

### B4. METEOR-M LRPT images · M
Polar-orbiting weather imagery at 137 MHz. NOAA's analogue APT satellites
were retired in 2025, so check which METEOR satellites are still sending.
Record baseband on the board to `/data/recordings` during a pass, then
decode with SatDump.
- **Extra hardware:** RTL-SDR, a V-dipole (about $15) or QFH antenna, and
  optionally a 137 MHz LNA and filter.

### B5. Local ADS-B aircraft display · S
Run `dump1090`/`readsb` on the board and serve a local map. You can keep it
local or feed it out, as you prefer.
- **Extra hardware:** RTL-SDR, a 1090 MHz antenna, and optionally a 1090 MHz
  filter and LNA (about $25).

### B6. APRS and ISS digipeater receive · S
Direwolf decoding 144.39 MHz (US APRS) and the ISS digipeater on
145.825 MHz.
- **Extra hardware:** RTL-SDR and a 2 m antenna.

### B7. Ku-band spectrum view with RTL-SDR · S
Your LNB's 950–1450 MHz IF is inside the RTL-SDR's range. View transponders
and beacons with real spectrum resolution, which complements A2.
- **Extra hardware:** LNB power inserter (13/18 V, about $10–15). The
  RTL-SDR's 4.5 V bias-tee can't power an LNB. DC block if the inserter
  lacks one. Dish as in A2.

## C. Platform work (makes everything above easier)

| Item | Effort | Hardware |
|---|---|---|
| Time sync: chrony over the USB link (the board has no RTC). Needed for pass prediction and logs | S | none |
| Mainline U-Boot (find DRAM timings via USB FEL), see [roadmap.md](roadmap.md) | M | none (USB cable) |
| A/B root filesystem updates over SSH (RAUC/SWUpdate) | M | none |
| Package rtl_tcp/decoders and the radio tool as Buildroot packages | S each | none |
| 3.3 V USB-serial adapter on the UART header for recovery | S | adapter (about $5–10) |
| Trace the RF front end: where the direct (mixer-bypass) path goes on v3.05, LNB-connector filter | M | multimeter, optionally a signal source |
