# Roadmap and maintenance

## Phase 1 — boot mainline Linux (this tree)
- Stock SPL + U-Boot 2018.09 (known-good DRAM timings) + mainline kernel,
  new DTS, Buildroot LTS rootfs.
- Verify on hardware: serial console, USB gadget (`10.10.10.10`), SSH,
  both SD slots, LEDs, `lnbctl status`, USB host with an RTL-SDR.

## Phase 2 — mainline U-Boot
- A13 is supported upstream (e.g. `A13-OLinuXino_defconfig`), but this
  board's DRAM settings (`CONFIG_DRAM_CLK`, `CONFIG_DRAM_ZQ`,
  `CONFIG_DRAM_EMR1`) are unknown. Find them by testing over **USB FEL**:
  with no bootable card, the A13 falls back to FEL, and
  `sunxi-fel uboot u-boot-sunxi-with-spl.bin` runs a candidate U-Boot from
  RAM without writing anything. Once stable (run memtester), add a
  `dreamcatcher_defconfig` for U-Boot to this tree and drop the stock blob.

## Phase 3 — nice to have
- A/B rootfs updates (RAUC or SWUpdate) so updates can be applied over SSH
  and rolled back.
- Trace PD4–PD22 and identify the LoRa chip and mixer; if it is an
  LR11xx/SX12xx, an open driver could replace `tuner.bin` for LoRa use.
- Mainline U-Boot DT and AXP209 regulator constraints (enables cpufreq).

## Keeping it maintained
- **Buildroot**: bump `BR_VERSION` in `Makefile` to each LTS point release
  (security fixes); move to the next LTS once a year. Check
  <https://buildroot.org/download.html>.
- **Kernel**: bump `BR2_LINUX_KERNEL_CUSTOM_VERSION_VALUE` to the latest
  6.18.y (<https://www.kernel.org>). When 6.18 nears EOL, move to the
  next LTS and re-check the DTS builds.
- `make` verifies Buildroot's SHA256 from its `.sign` file. For full
  assurance, also verify the PGP signature on that file.
- Keep this directory in git; `backup/`, `build/` and `secrets/` are
  ignored on purpose.
