# Dreamcatcher v3.05 hardware map

Sources: board photo, and the stock Skylark 5.8 card (DTB
`sun5i-a13-dreamcatcher.dtb`, `boot.scr`, init scripts, `tuner`,
`lnbstatus.sh`). "Inferred" means deduced from software behaviour and not
confirmed against a schematic. No schematic for this revision is public; the
`Othernet-Project/Dreamcatcher` GitHub repo covers the later ESP32 "2301"/DC4
board, not this one.

![Dreamcatcher v3.05 hardware architecture](hardware-architecture.svg)

## Core

| Item | Detail |
|---|---|
| SoC | Allwinner A13 (sun5i), 1× Cortex-A8, NEON |
| RAM | 1× SK Hynix H5TQ2G63GFR DDR3 = 256 MB |
| PMIC | X-Powers AXP209 on I2C0 @ 0x34 (stock DT declares no regulators) |
| Boot | microSD in **SD0_OS** (mmc0, PF0–PF5, card-detect PG0 active-low) |
| Data card | **SD2_DATA** (mmc2, PC6–PC11 4-bit, card-detect PC12 active-low) |
| Console | UART1 on PG3/PG4 (TX/RX header), 115200 8N1 → `ttyS0` |
| Audio | A13 internal codec, headphone jack |
| Thermal | A13 internal sensor (`sun5i-a13-ts`), passive trip 85 °C, critical 100 °C |
| Stock bootloader | sunxi SPL + U-Boot 2018.09 at 8 KiB–448 KiB on the card, board name "Othernet A13-dreamcatcher" |

## USB

| Port | Detail |
|---|---|
| OTG (musb) | `dr_mode = otg`; ID detect PG2 (pull-up), VBUS detect PG1 (pull-down), VBUS enable PD15. Stock OS ran `g_cdc` (ECM + ACM) here → laptop sees a USB NIC + `/dev/ttyACM0` |
| Host (EHCI/OHCI) | VBUS enable PD26. Use for an RTL-SDR or Wi-Fi dongle |
| usb2-vbus (PH3) | Declared but disabled in stock DT |

Wi-Fi is **not on the board**: the stock image ships drivers for USB dongles
(rtl8192cu, rtl8723bu, mt7601u, rt2800usb, …) and runs hostapd on `wlan0`.

## LEDs (active-high)

| GPIO | Function |
|---|---|
| PD12 | heartbeat |
| PD13 | storage (SD0 activity) |
| PD2 | external storage (SD2 activity) |
| PD3 | audio |

## RF front end

Identified in Dec 2026. See [radio.md](radio.md) for the evidence, the
capabilities and the sources.

| Item | Detail |
|---|---|
| Transceiver | **Semtech SX1280** 2.4 GHz LoRa/FLRC/GFSK/BLE on **SPI2** (PE0–PE3, `/dev/spidev2.0`). BUSY PB4, DIO1 PB3, NRESET PD19. Firmware register reads `0xA9B5` on this board |
| Mixer / synthesizer | **Qorvo RFFC5072** (85–5400 MHz LO, 52 MHz reference), bit-banged 3-wire bus: SDATA PE5, SCLK PE6, ENX PE7, RESETX PE8 |
| RF connector | v3.05 has **one** connector, labelled **LNB**: LNB → mixer → SX1280 fixed at 2451 MHz (LO = \|IF − 2451 MHz\|). The v3.0 board also had a DIRECT port (SX1280 only, could transmit). v3.05 has none, although the stock software keeps a mixer-bypass mode. Where that path goes is untraced |
| LNB bias-tee controller | I2C0 @ **0x60**, register layout of the **TI TPS6523x** family (inferred). Output 13 / 13.4 / 13.8 / 14.2 / 18 / 18.6 / 19.2 / 19.8 V, 22 kHz tone, overcurrent/thermal flags. **No 5 V setting.** |
| LEDs | "TX" PD5, "Direct" PD20 (used by Othernet's chat application) |
| SPI0 (PC0–PC3), SPI1 (PG9–PG12) | Exposed as spidev in stock DT; use unknown |

The stock tuner supported LNB LOs of 10.75 GHz (single-band "mk1", e.g.
Avenger PLL312S-2) and 9.75/10.6 GHz (universal, LNB id `sy011001`).

**There is no general-purpose SDR on this board.** The SX1280 decodes only
LoRa/FLRC/GFSK/BLE packets in channels of 200 kHz or more. For Inmarsat
STD-C or other narrowband signals, plug an RTL-SDR into the USB host port.

## GPIOs with unknown purpose

Driven as outputs by the stock DT `led_pins` group but not mapped to LEDs:
PD4, PD6, PD7, PD10, PD11, PD14, PD21, PD22 (PD5 is the "TX" LED). PD24–PD27 are read by `boot.scr` as a 4-bit **board ID**. PB8 was an
(unused) AHCI power pin. Leave these alone until traced on the PCB.

## Stock card layout

| Partition | Size | Content |
|---|---|---|
| (raw, 8 KiB) | ~440 KiB | SPL + U-Boot 2018.09 |
| p1 FAT | 300 MB | `zImage` (Linux 4.10.6), DTB, `boot.scr`, `skylark-dc-2003041129.ksop` (squashfs → ISO9660 rootfs, Buildroot 2016.02, built 2020-03-04) |
| p2 swap | 245 MB | |
| p3 f2fs | 245 MB | `/mnt/conf` overlay (shadow, network, Skylark config) |
| p4 f2fs | 6.6 GB | `/mnt/downloads` (content, logs, cache) |
