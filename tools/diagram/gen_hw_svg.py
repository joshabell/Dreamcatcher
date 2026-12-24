#!/usr/bin/env python3
"""Generate docs/hardware-architecture.svg (Dreamcatcher v3.05 block diagram)."""
import sys
from html import escape

W, H = 1440, 1010
out = []
def a(s): out.append(s)

TXT, SUB = "#1f2328", "#57606a"
SOC_S, SOC_F = "#3b6db3", "#eaf1fb"
RF_S, RF_F = "#b7791f", "#fdf4e4"
PCB_S, PCB_F = "#5f8a55", "#f4f8f2"
IO_S = "#57606a"
EXT_S = "#8c959f"
PWR = "#cf5f27"

def text(x, y, s, size=11, weight="normal", fill=TXT, anchor="start", italic=False):
    st = ' font-style="italic"' if italic else ""
    a(f'<text x="{x}" y="{y}" font-size="{size}" font-weight="{weight}" fill="{fill}" '
      f'text-anchor="{anchor}"{st}>{escape(s)}</text>')

def rect(x, y, w, h, stroke, fill="#ffffff", dash=False, rx=6, sw=1.4):
    d = ' stroke-dasharray="6 4"' if dash else ""
    a(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="{rx}" fill="{fill}" '
      f'stroke="{stroke}" stroke-width="{sw}"{d}/>')

def box(x, cy, w, h, title, lines, stroke, fill="#ffffff", dash=False, center=True):
    y = cy - h / 2
    rect(x, y, w, h, stroke, fill, dash)
    n = 1 + len(lines)
    lh = 14
    ty = cy - (n - 1) * lh / 2 + 4
    tx, anc = (x + w / 2, "middle") if center else (x + 10, "start")
    text(tx, ty, title, 12, "600", TXT, anc)
    for i, l in enumerate(lines):
        text(tx, ty + (i + 1) * lh, l, 10.5, "normal", SUB, anc)

def line(x1, y1, x2, y2, color="#424a53", dash=False, arrow=None, sw=1.4):
    d = ' stroke-dasharray="5 4"' if dash else ""
    m = ""
    if arrow in ("end", "both"):
        m += ' marker-end="url(#arr)"'
    if arrow in ("start", "both"):
        m += ' marker-start="url(#arrs)"'
    a(f'<line x1="{x1}" y1="{y1}" x2="{x2}" y2="{y2}" stroke="{color}" stroke-width="{sw}"{d}{m}/>')

def poly(pts, color="#424a53", dash=False):
    d = ' stroke-dasharray="5 4"' if dash else ""
    p = " ".join(f"{x},{y}" for x, y in pts)
    a(f'<polyline points="{p}" fill="none" stroke="{color}" stroke-width="1.4"{d}/>')

a(f'<svg xmlns="http://www.w3.org/2000/svg" width="{W}" height="{H}" viewBox="0 0 {W} {H}" '
  f'font-family="-apple-system, BlinkMacSystemFont, \'Segoe UI\', Helvetica, Arial, sans-serif">')
a('<title>Othernet (Outernet) Dreamcatcher v3.05 hardware architecture</title>')
a('<defs>'
  '<marker id="arr" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto">'
  '<path d="M0,0 L10,5 L0,10 z" fill="#424a53"/></marker>'
  '<marker id="arrs" viewBox="0 0 10 10" refX="1" refY="5" markerWidth="7" markerHeight="7" orient="auto">'
  '<path d="M10,0 L0,5 L10,10 z" fill="#424a53"/></marker>'
  '</defs>')
rect(0, 0, W, H, "#d0d7de", "#ffffff", rx=10, sw=1)

text(40, 42, "Othernet (Outernet) Dreamcatcher v3.05: hardware architecture", 20, "700")
text(40, 64, "Allwinner A13 board, mapped from the stock firmware, Othernet's open-source radio code and "
     "probes on the board. No public schematic exists.", 12, "normal", SUB)

# Rows (vertical centres) shared by the SoC blocks and what they connect to
R = [410 + 62 * i for i in range(8)]
BH = 46

# --- PCB outline
rect(20, 190, 1110, 725, PCB_S, PCB_F, rx=12, sw=1.6)
text(1114, 212, "DREAMCATCHER v3.05 PCB", 11, "700", PCB_S, "end")

# --- External: LNB
box(40, 128, 300, 64, "Ku-band LNB (off-board)",
    ["e.g. Avenger PLL312S-2, LO 10.75 GHz", "11.7–12.2 GHz → IF 950–1450 MHz"],
    EXT_S, dash=True)
line(190, 160, 190, R[0] - 40, arrow=None, sw=2)
text(200, 222, "coax → LNB connector (only RF port)", 10.5, "600", SUB)
text(200, 238, "↓ IF 950–1450 MHz", 10.5, "normal", SUB)
text(200, 254, "↑ 13–19.8 V DC + 22 kHz tone", 10.5, "normal", SUB)

# --- RF front end group
DIRECT_Y = R[4] + 88
rect(40, 300, 300, DIRECT_Y + 22 + 18 - 300, RF_S, RF_F, rx=10)
text(52, 320, "RF FRONT END", 11, "700", RF_S)
box(60, R[0], 260, 80, "LNB bias-tee controller",
    ["I2C0 @ 0x60, TI TPS6523x-like*", "13 / 18 V (+ steps), 22 kHz tone", "no 5 V setting · off at boot"], RF_S)
line(190, R[0] + 40, 190, R[2] - 32, arrow="end")
text(198, (R[0] + 40 + R[2] - 32) / 2 + 4, "IF", 10.5, "normal", SUB)
box(60, R[2], 260, 64, "Qorvo RFFC5072 mixer / synth",
    ["LO 85–5400 MHz · 52 MHz reference", "LO = |IF − 2451 MHz|"], RF_S)
line(190, R[2] + 32, 190, R[4] - 36, arrow="end")
text(198, (R[2] + 32 + R[4] - 36) / 2 + 4, "2451 MHz", 10.5, "normal", SUB)
box(60, R[4], 260, 72, "Semtech SX1280 transceiver",
    ["2.4 GHz LoRa / FLRC / GFSK / BLE", "TX up to +13 dBm · not an SDR"], RF_S)
line(190, DIRECT_Y - 22, 190, R[4] + 36, dash=True)
box(60, DIRECT_Y, 260, 44, "Direct path (mixer bypass)", ["no connector on v3.05 · route untraced"], RF_S, dash=True)

# --- LEDs (on board, left bottom)
box(60, R[7], 260, 64, "Status LEDs",
    ["PD12 heartbeat · PD13 SD0 · PD2 SD2", "PD3 audio · PD5 TX · PD20 Direct"], IO_S)

# --- PMIC and RAM
box(420, 243, 200, 56, "X-Powers AXP209 PMIC", ["I2C0 @ 0x34 · power rails"], IO_S)
box(680, 243, 200, 56, "256 MB DDR3", ["1× SK Hynix H5TQ2G63GFR"], IO_S)
line(520, 271, 520, 300, PWR, sw=2.2)
text(528, 290, "power", 10, "600", PWR)
line(780, 271, 780, 300, sw=2.2)
text(788, 290, "DRAM bus", 10, "600", SUB)

# --- SoC
soc_bottom = R[7] + BH / 2 + 18
rect(400, 300, 500, soc_bottom - 300, SOC_S, SOC_F, rx=10, sw=1.8)
text(650, 328, "Allwinner A13 (sun5i)", 15, "700", TXT, "middle")
text(650, 346, "1× ARM Cortex-A8 with NEON · mainline Linux 6.18", 11, "normal", SUB, "middle")

LX, RX_, BW = 414, 662, 224
left = [
    ("I2C0", ["AXP209 @ 0x34 · bias-tee @ 0x60"]),
    ("GPIO PD24–PD27", ["4-bit board ID (read by boot.scr)"]),
    ("GPIO PE5–PE8", ["mixer 3-wire bus (bit-banged)"]),
    ("SPI0 · SPI1", ["PC0–PC3 · PG9–PG12 (spidev, unused)"]),
    ("SPI2 + GPIO", ["PE0–PE3 → /dev/spidev2.0", "BUSY PB4 · DIO1 PB3 · RESET PD19"]),
    ("GPIO PD4, 6, 7, 10, 11, 14, 21, 22", ["outputs, purpose unknown"]),
    None,
    ("GPIO (LEDs)", ["PD2 · PD3 · PD5 · PD12 · PD13 · PD20"]),
]
right = [
    ("USB OTG (MUSB)", ["ID PG2 · VBUS det PG1 · en PD15"]),
    ("USB host (EHCI/OHCI)", ["VBUS enable PD26"]),
    ("MMC0", ["PF0–PF5 · card detect PG0"]),
    ("MMC2 (4-bit)", ["PC6–PC11 · card detect PC12"]),
    ("UART1", ["PG3 TX / PG4 RX → ttyS0"]),
    ("Audio codec", ["internal DAC / ADC"]),
    ("Thermal sensor", ["trip 85 °C · critical 100 °C"]),
    None,
]
for i, b in enumerate(left):
    if b:
        box(LX, R[i], BW, BH + (8 if len(b[1]) > 1 else 0), b[0], b[1], SOC_S)
for i, b in enumerate(right):
    if b:
        box(RX_, R[i], BW, BH, b[0], b[1], SOC_S)

# --- Left-side links into the SoC
line(340, R[0], LX, R[0], sw=1.6)                       # I2C0 -> bias-tee
poly([(370, R[0]), (370, 243), (420, 243)])             # I2C0 -> AXP209
a(f'<circle cx="370" cy="{R[0]}" r="3" fill="#424a53"/>')
text(376, R[0] - 6, "I2C0", 10, "600", SUB)
line(340, R[2], LX, R[2], sw=1.6)                       # GPIO 3-wire -> mixer
text(377, R[2] - 6, "3-wire", 10, "600", SUB, "middle")
line(340, R[4], LX, R[4], sw=1.6)
text(377, R[4] - 6, "SPI2", 10, "600", SUB, "middle")
line(340, R[7], LX, R[7])

# --- Right side: on-board connectors, then off-board devices
CX, CW = 940, 170
conns = [
    ("USB OTG port", ["device mode in this OS"]),
    ("USB host port", ["5 V VBUS to dongle"]),
    ("SD0_OS microSD", ["boot ROM → SPL + U-Boot", "→ Linux (this OS)"]),
    ("SD2_DATA microSD", ["data card (optional)"]),
    ("UART header", ["TX / RX / 3V3 · 115200"]),
    ("Headphone jack", []),
    None,
    None,
]
for i, c in enumerate(conns):
    if c:
        h = BH + (10 if len(c[1]) > 1 else 0)
        box(CX, R[i], CW, h, c[0], c[1], IO_S)
        line(RX_ + BW, R[i], CX, R[i], sw=1.6)

EX, EW = 1180, 236
box(EX, R[0], EW, 56, "Host computer (off-board)",
    ["CDC-ECM network, board = 10.10.10.10", "CDC-ACM serial /dev/ttyACM0"], EXT_S, dash=True)
line(CX + CW, R[0], EX, R[0], sw=1.6)
box(EX, R[1], EW, 56, "USB dongles (off-board)",
    ["RTL-SDR (e.g. L-band, Inmarsat STD-C)", "Wi-Fi client adapters"], EXT_S, dash=True)
line(CX + CW, R[1], EX, R[1], sw=1.6)

# --- Legend
ly = 948
rect(40, ly - 12, 28, 18, PCB_S, "#ffffff", rx=3)
text(76, ly + 2, "on the board", 11, "normal", SUB)
rect(180, ly - 12, 28, 18, EXT_S, "#ffffff", dash=True, rx=3)
text(216, ly + 2, "off-board / external", 11, "normal", SUB)
line(370, ly - 3, 400, ly - 3, PWR, sw=2.2)
text(408, ly + 2, "power", 11, "normal", SUB)
line(470, ly - 3, 500, ly - 3, dash=True)
text(508, ly + 2, "not traced", 11, "normal", SUB)
text(600, ly + 2, "* inferred from software behaviour, not confirmed against a schematic", 11,
     "normal", SUB, italic=True)
text(40, ly + 30, "Sources: docs/hardware.md and docs/radio.md (stock DTB and tuner.bin, "
     "Othernet's Dreamcatcher-Packet-Tester, on-board SPI probes). Wi-Fi needs a USB dongle.", 11, "normal", SUB)

a("</svg>")
open(sys.argv[1], "w").write("\n".join(out) + "\n")
