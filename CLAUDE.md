# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

A Buildroot BR2_EXTERNAL tree that builds a replacement OS for the Othernet Dreamcatcher v3.05 (Allwinner A13 / sun5i, Cortex-A8, 256 MB, AXP209 PMIC). The output is one SD card image, `build/output/images/sdcard.img`. See README.md for the user-facing overview and docs/hardware.md for the pin map.

**Hard constraint:** the OS is internal-only. Do not add Othernet services, telemetry, remote access, or anything that phones home. docs/stock-image-audit.md lists what the stock firmware did, so you know what not to reintroduce.

There are no tests and no linter. You verify a change by building it, then booting it on the board.

## Build commands

The top-level `Makefile` downloads Buildroot (version pinned by `BR_VERSION`) and runs it with `O=build/output BR2_EXTERNAL=br2-external BR2_DL_DIR=build/dl`. A full build from scratch takes about 1.5 h. For incremental work, call Buildroot directly:

```sh
B="make -C build/buildroot-2025.02.21 O=$PWD/build/output BR2_EXTERNAL=$PWD/br2-external BR2_DL_DIR=$PWD/build/dl"
$B dreamcatcher_defconfig            # after editing configs/dreamcatcher_defconfig
$B linux-reconfigure all             # after editing linux.fragment
$B linux-rebuild all                 # after editing only the DTS (~40 s)
$B all                               # after editing rootfs-overlay/ or the post-* scripts
```

`make bootloader` extracts the stock sunxi SPL + U-Boot 2018.09 from `backup/*-stock.img` into `build/stock-bootloader.bin`. `post-image.sh` writes it raw at 8 KiB. The board's DRAM timings are unknown, so mainline U-Boot hasn't been possible yet. That is phase 2 in docs/roadmap.md.

## Architecture: how the pieces connect

- **Kernel** = `sunxi_defconfig` + `board/dreamcatcher/linux.fragment`, with the version pinned in the defconfig. The DTS (`board/dreamcatcher/dts/`) includes the upstream `sun5i-a13.dtsi`.
- **Kconfig drops options silently** when their dependencies aren't met. `post-image.sh` checks every line of `linux.fragment` against the final kernel `.config` and fails the build on any mismatch. Don't remove that check. If it fires, fix the dependency or delete the line. Buildroot does the same with defconfig options (for example, `I2C_TOOLS` needs `BUSYBOX_SHOW_OTHERS`), so after editing the defconfig, grep `build/output/.config` for each new option.
- **Storage:** p1 is FAT BOOT (zImage, dtb, boot.scr from `boot.cmd`), p2 is the read-only ext4 root, and p3 is `/data`. `S01data` mounts p3. On first boot it grows the partition with sfdisk, reboots, then runs resize2fs. Anything that must persist goes under `/data`: SSH host key, `authorized_keys`, `/data/etc/*` toggles, seedrng, and syslog at `/data/log/messages`.
- **Boot sequence** is busybox init with the scripts in `rootfs-overlay/etc/init.d/`, in order:
  - S05 turns the LNB off.
  - S15 starts the watchdog.
  - S30 sets up the USB gadget via configfs (CDC-ECM `usb0` + ACM `ttyGS0`, MACs derived from the SID).
  - S35 loads the nftables firewall.
  - S41 starts Wi-Fi on a USB dongle. If `/data/etc/wpa_supplicant.conf` exists it joins that network as a client; otherwise it runs an access point (hostapd, 10.42.0.1). It also writes `/run/dnsmasq.d/` and adds the `wlan0` firewall rules for whichever mode is active.
  - S50 starts sshd.
  - S60 starts rtl_tcp, but only if `/data/etc/rtl_tcp.enable` exists.
  - S70 starts `dcportal`, the radio web portal, under a supervisor loop.
  - S80 starts dnsmasq, which serves DHCP on usb0 with no gateway or DNS. In AP mode it also serves DHCP on wlan0, plus DNS that answers every name with 10.42.0.1 (the captive portal). `port` must be set in only one place, `/run/dnsmasq.d/00-dns.conf`, because dnsmasq refuses to start if the keyword repeats. When that happened it took down USB DHCP too.
- **Portal** (`portal/`, docs/portal.md) is a stdlib-only Go binary built by `br2-external/package/dcportal` using the prebuilt host Go. It opens spidev, gpiochip and i2c as root, then drops to the `radio` user. The web UI is embedded in the binary, so after a change run `$B dcportal-rebuild all`. Settings come from `/etc/default/portal`, overridden by `/data/etc/portal.conf`. The radio drivers under `portal/radio/` are derived from HackRF and Othernet code, both GPL-2.0.
- **Secrets:** `post-build.sh` installs `secrets/authorized_keys`, and `secrets/root.hash` if it exists. Without root.hash the root password is locked, so the serial login can't work and SSH with a key is the only way in.

## Gotchas already hit

- The MUSB OTG port needs `&otg_sram { status = "okay"; }`. Without it the probe fails with -EBUSY and the board never appears on USB. It also needs `dr_mode = "peripheral"`.
- IPv6 is deliberately off. That means the nftables `inet` family isn't available (`NF_TABLES_INET` depends on IPv6), so the firewall uses an `ip` table, and sysctl and sshd are IPv4-only.
- `sunxi_defconfig` turns WIRELESS and WLAN off. The fragment turns them back on for USB Wi-Fi dongles.
- The board has **no RTL-SDR**. The on-board radio is a Semtech SX1280 (2.4 GHz LoRa) on SPI2 behind a Qorvo RFFC5072 mixer, which is bit-banged on PE5–PE8. Pins, evidence and limits are in docs/radio.md, and `tools/radio-probe/` has read-only checks. It is not an SDR, so narrowband work uses a USB dongle on the EHCI host port. The diagram is generated: edit `tools/diagram/gen_hw_svg.py`, then run `python3 tools/diagram/gen_hw_svg.py docs/hardware-architecture.svg`.
- The LNB bias-tee (I2C0 0x60, TPS6523x-like) can only output 13–19.8 V. It can't supply 5 V for L-band LNAs.
- The board has no RTC and no NTP, so the clock starts at 1970 on every boot.

## Working with the device

- Over the USB cable: `ssh root@10.10.10.10`. The laptop gets a 10.10.10.x address by DHCP. The serial console is `/dev/ttyACM0`, and the UART header is PG3/PG4 at 115200.
- **To test overlay-only changes without reflashing**, pipe the files over SSH, then put root back to read-only:
  ```sh
  cd build/output/target && tar -cf - etc/foo | ssh root@10.10.10.10 'mount -o remount,rw / && tar -xf - -C / && sync && mount -o remount,ro /'
  ```
  Don't background the remote command with `&`, or `tar` loses its stdin.
  If you replace a binary that is running (for example `dcportal`), `remount,ro` fails with "busy". Restart the service first, then remount.
- **Flashing** (the card reader is usually `/dev/sdb`; check with `lsblk` and look for labels BOOT/rootfs/data). `sudo` has no TTY here, so use `pkexec`:
  ```sh
  pkexec sh -c 'dd if=…/sdcard.img of=/dev/sdX bs=4M conv=fsync && cmp -n $(stat -c%s …/sdcard.img) …/sdcard.img /dev/sdX && echo VERIFIED'
  ```
  The desktop auto-mounts BOOT read-write right afterwards. Unmount it with `udisksctl unmount`. To debug a board that won't boot, mount p3 read-only (`udisksctl mount -o ro -b /dev/sdX3`) and read `/data/log/messages`.
- `backup/dreamcatcher-3.05-skylark-5.8-stock.img` is the only copy of the original firmware, verified against `backup/SHA256SUMS`. Never write to it or delete it.
