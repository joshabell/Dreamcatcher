# Stock image security audit (Skylark 5.8, build 2020-03-04)

Backup: `backup/dreamcatcher-3.05-skylark-5.8-stock.img`
(SHA256 in `backup/SHA256SUMS`). Audited read-only on 2026-12-23.

| # | Finding | Risk |
|---|---|---|
| 1 | **Linux 4.10.6** (EOL 2017), Buildroot 2016.02 userland | Hundreds of unpatched kernel and library CVEs |
| 2 | **Telemetry** to `https://telemetry.othernet.is/…/statusdata` every 300 s, including MAC ID, LAN IP, uptime, version | Privacy leak; data goes to whoever controls the defunct domain now |
| 3 | **Reverse-SSH remote access** (`S11remotesetup`, `S93remote`) to `hub.othernet.is` if a `REMOTE` key file is present on the card or USB stick (dormant on this unit) | Remote root-level access path for anyone who can drop a file on external storage |
| 4 | **vsftpd with `anonymous_enable=YES`, `write_enable=YES`** | Unauthenticated file access on the LAN/Wi-Fi |
| 5 | dropbear **2015.71**, password logins enabled; `othernet` and `guest` accounts with SHA-512 password hashes of unknown (likely factory-default) passwords | Weak/unknown credentials; old SSH server |
| 6 | Wi-Fi access point "Othernet" (hostapd) | Open AP by default in Othernet docs |
| 7 | USB DHCP hands the host a **default route via the device** (10.10.10.10) | Host traffic can be routed through the device |
| 8 | Closed-source `ondd`, `tuner.bin`; OS.js web desktop on :80; MP3 stream on :8090 | Unauditable, large attack surface |
| 9 | Writable rootfs overlay on f2fs, swap on SD | SD wear and corruption on power loss |

## How the new OS addresses these

| # | Fix |
|---|---|
| 1 | Mainline Linux 6.18 LTS, Buildroot LTS, PIE/SSP/RELRO/FORTIFY on all binaries, kernel hardening options |
| 2, 3, 8 | All Othernet software removed; nothing phones home |
| 4, 6 | No FTP, no access point. Optional Wi-Fi is **client** only, from a config you supply |
| 5 | OpenSSH, **key-only**, no password logins; root password locked unless you supply a hash |
| 7 | DHCP on the USB link hands out **no gateway and no DNS**; forwarding disabled; nftables default-deny inbound |
| 9 | Read-only root filesystem; persistent data on a separate ext4 `/data`; no swap; hardware watchdog |
