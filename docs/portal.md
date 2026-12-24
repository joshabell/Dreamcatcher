# Radio portal

`dcportal` is a small web app on the board for experimenting with the
on-board radio from a phone. It is a single Go binary (stdlib only, with the
web UI embedded) that talks to the hardware directly:

| Part | Interface | Used for |
|---|---|---|
| SX1280 | `/dev/spidev2.0`, BUSY/DIO1/NRESET on gpiochip0 | RSSI, LoRa RX/TX, raw commands |
| RFFC5072 mixer | bit-banged on PE5–PE8 (gpiochip0) | LO for the LNB path |
| LNB bias-tee | `/dev/i2c-0` @ 0x60 | 13/18 V, 22 kHz tone |

Source: `portal/`. Buildroot package: `br2-external/package/dcportal`.

## Connecting

- **Wi-Fi (default):** if a USB Wi-Fi dongle that supports AP mode is plugged
  in and `/data/etc/wpa_supplicant.conf` does *not* exist, `S41wifi` starts an
  open access point named `Dreamcatcher-XXXX`, where XXXX comes from the chip
  ID. Phones see a captive portal and open the login page; otherwise browse
  to http://10.42.0.1/.
- **USB cable:** http://10.10.10.10/

The default PIN is **0000**.

## Pages

- **Status:** radio chip health, LNB output, temperature, Wi-Fi.
- **Dish:** LNB power (off / 13 V / 18 V, 22 kHz tone) plus a live signal
  meter at one IF frequency, with peak hold, an audio tone that rises with
  signal, and a history chart. Use it to peak a Ku dish on a transponder (IF =
  downlink − 9750/10600 MHz for a universal LNB, − 10750 MHz for a
  10.75 GHz PLL LNB; check the LO printed on your LNB). Each reading covers
  roughly 1.6 MHz.
- **Sweep:** steps the receiver across a range and plots RSSI (presets: Ku
  IF 950–1450, full IF 950–2150, 2.4 GHz direct).
- **LoRa:** SX1280 LoRa receiver with SF/BW/CR/preamble/CRC/IQ settings and a
  packet list (text/hex). Transmit is optional (see below).
- **Expert:** raw SX1280 SPI commands (with presets) and a read/write view of
  the RFFC5072 registers.

The Stop button in the header returns the radio to standby. Only one radio
job (meter, sweep or LoRa RX) runs at a time.

### How "mixed" mode works

The SX1280 always receives at 2451 MHz (this was the stock design). To tune an
L-band IF the mixer LO is set to |2451 − IF| MHz. The portal corrects the
SX1280 frequency for the LO's step size. "Direct" mode skips the mixer and
tunes the SX1280 itself across 2390–2510 MHz. On v3.05 it is not known
where the direct path connects, because the board has only the LNB connector.

Known artefact: a spike near **1225.5 MHz** in mixed sweeps is internal. There
the LO equals 1225.5 MHz and its 2nd harmonic lands on 2451 MHz.

## Configuration

Defaults are in `/etc/default/portal` (read-only). Override any of them in
`/data/etc/portal.conf`, which persists:

```sh
ssh root@10.10.10.10
mount | grep /data          # /data is writable
cat >> /data/etc/portal.conf <<'X'
PORTAL_PIN=482916
WIFI_SSID=dish-tool
WIFI_PASSPHRASE=a-long-passphrase   # 8+ chars switches the AP to WPA2
X
/etc/init.d/S41wifi restart && /etc/init.d/S70portal restart
```

| Key | Default | Meaning |
|---|---|---|
| `PORTAL_ENABLED` | `1` | `0` = no access point and no portal |
| `PORTAL_PIN` | `0000` | PIN for the web page |
| `WIFI_SSID` | *(empty)* | empty = `Dreamcatcher-XXXX` |
| `WIFI_CHANNEL` | `6` | 2.4 GHz channel |
| `WIFI_COUNTRY` | `US` | regulatory domain |
| `WIFI_PASSPHRASE` | *(empty)* | empty = open; 8–63 chars = WPA2-PSK |
| `RADIO_TX_ENABLED` | `0` | `1` allows LoRa transmit |
| `RADIO_TX_MAX_DBM` | `0` | transmit power cap, −18..13 dBm |
| `PORTAL_LISTEN` | `:80` | listen address |

Logs: `grep dcportal /data/log/messages`.

## Transmit policy

Transmit is **off** by default and enforced on the server, not just in the UI:

- `RADIO_TX_ENABLED=1` must be set;
- power is capped at `RADIO_TX_MAX_DBM`;
- only in direct mode, and only while LNB power is off (so the radio can't
  transmit into a powered LNB);
- raw SX1280 commands that start transmission (SetTx, SetTxContinuousWave,
  SetTxContinuousPreamble, SetAutoTx) are refused unless TX is enabled.

The board is not a certified transmitter. Use a cable and attenuator to
another receiver, or operate under an amateur licence.

## Security notes

- The access point is **open** by default. Anyone in range can join and see
  the login page. Set `WIFI_PASSPHRASE` if that matters.
- The PIN is a speed bump, not strong security. Sessions are tied to the
  client IP, cookies are HttpOnly + SameSite=Strict, and five wrong PINs lock
  logins out for 30 s (doubling after that). API writes also need an `X-DC`
  header, which stops cross-site form posts.
- SSH is **not** reachable from the access point, only over USB (and over
  Wi-Fi in client mode).
- There is no NAT or routing, so Wi-Fi clients can't reach anything except
  the board. DNS answers every name with the board's address, and nothing
  leaves the device.
- `dcportal` runs as the unprivileged `radio` user. It opens the radio device
  files as root at startup, then drops privileges.

## Licence

The SX1280 and RFFC5072 drivers in `portal/radio/` are derived from HackRF
(`rffc5071.c`) and Othernet's Dreamcatcher packet tester. Both are
GPL-2.0-or-later, so the portal is GPL-2.0-or-later too.
