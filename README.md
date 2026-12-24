# Dreamcatcher community OS

A small, maintainable, internal-only Linux for the **Othernet Dreamcatcher
v3.05** (Allwinner A13, 256 MB). It replaces the unsupported Skylark 5.8
firmware. All Othernet services are removed and nothing phones home.

- Mainline **Linux 6.18 LTS** + **Buildroot LTS**, hardened toolchain flags
- Read-only root filesystem, persistent `/data`, hardware watchdog
- USB link to your computer: Ethernet (`10.10.10.10`) + serial console
- OpenSSH, **keys only**; nftables default-deny; no FTP, no web UI, no AP
- RTL-SDR support (`rtl_tcp`, off by default) for a USB dongle
- `lnbctl` for the on-board LNB bias-tee (**off at boot**)

See [docs/hardware.md](docs/hardware.md), [docs/stock-image-audit.md](docs/stock-image-audit.md),
[docs/roadmap.md](docs/roadmap.md), [docs/radio.md](docs/radio.md), [docs/backlog.md](docs/backlog.md)
and [docs/secrets.md](docs/secrets.md).

## Hardware

![Dreamcatcher v3.05 hardware architecture](docs/hardware-architecture.svg)

An Allwinner A13 with 256 MB DDR3 and an AXP209 PMIC. The RF front end is an
LNB bias-tee, a Qorvo RFFC5072 mixer and a Semtech SX1280 2.4 GHz LoRa
transceiver. The radio works under this OS but is **not an SDR**, so narrowband
work (Inmarsat STD-C, weather satellites, ADS-B) uses a USB RTL-SDR on the host
port. See [docs/hardware.md](docs/hardware.md) for pins,
[docs/radio.md](docs/radio.md) for the radio, and
[docs/backlog.md](docs/backlog.md) for project ideas and the hardware each needs.

## Layout

```
Makefile                      build wrapper (downloads Buildroot LTS)
br2-external/                 Buildroot external tree
  configs/dreamcatcher_defconfig
  board/dreamcatcher/
    dts/sun5i-a13-dreamcatcher.dts   mainline device tree
    linux.fragment                   kernel options on top of sunxi_defconfig
    boot.cmd, genimage.cfg           boot script, SD card layout
    post-build.sh, post-image.sh, users.table
    rootfs-overlay/                  init scripts, firewall, sshd, lnbctl …
  package/dcportal/                  Buildroot package for portal/
portal/                       radio web portal (Go, stdlib only) + web UI
docs/                         hardware map, radio, backlog, audit, roadmap
tools/radio-probe/            read-only SX1280 / RFFC5072 checks (run on the board)
tools/diagram/                generator for docs/hardware-architecture.svg
backup/   (git-ignored)       stock card image + extracted boot files
secrets/  (git-ignored)       authorized_keys, optional root.hash
build/    (git-ignored)       Buildroot, downloads, output
```

## Build

On a new machine, set up the files that are kept out of git first (SSH key,
optional root password, stock bootloader). See [docs/secrets.md](docs/secrets.md).

Needs the usual Buildroot host packages (gcc, g++, make, perl, python3,
rsync, bc, cpio, unzip, file, wget/curl). The first build takes about an hour.

```sh
ssh-keygen -t ed25519                  # if you have no key yet
cp ~/.ssh/id_ed25519.pub secrets/authorized_keys
make bootloader                        # extracts stock SPL/U-Boot from backup/
make                                   # -> build/output/images/sdcard.img
```

## Flash

Use a **new** microSD card and keep the original Skylark card as a fallback.

```sh
lsblk                                  # find the card, e.g. /dev/sdX
sudo dd if=build/output/images/sdcard.img of=/dev/sdX bs=4M conv=fsync status=progress
```

Put it in the **SD0_OS** slot. The first boot grows `/data` to fill the card
and reboots once by itself.

## Use

```sh
ssh root@10.10.10.10                   # over the USB cable
screen /dev/ttyACM0 115200             # USB serial console (needs secrets/root.hash)
lnbctl status | off | on 13|18 [tone]  # LNB bias-tee (13–19.8 V only!)
touch /data/etc/rtl_tcp.enable && /etc/init.d/S60rtltcp start
```

### Radio portal over Wi-Fi

With a USB Wi-Fi dongle that supports AP mode (tested: RTL8188CU), the board
runs an open access point called `Dreamcatcher-XXXX`. Join it with a phone:
the captive-portal sheet opens the radio page (or browse to
http://10.42.0.1/). The default PIN is `0000`. The same page is at
http://10.10.10.10/ over the USB cable. The page has a dish-pointing meter with
LNB power control, an IF power sweep, a 2.4 GHz LoRa receiver (transmit is off
by default), and raw SX1280 / RFFC5072 register access. See
[docs/portal.md](docs/portal.md) to change the PIN or SSID, add WPA2, or enable
transmit.

To use Wi-Fi as a client instead, put a `wpa_supplicant.conf` in `/data/etc/`.
That disables the access point.
