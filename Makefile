# Dreamcatcher community OS — build wrapper around Buildroot (LTS).
#
#   make bootloader   extract stock SPL+U-Boot from backup/ (once)
#   make              download Buildroot, configure, build -> build/output/images/sdcard.img
#   make menuconfig   adjust Buildroot config (then `make savedefconfig`)
#   make linux-menuconfig / make clean / make distclean

BR_VERSION   ?= 2025.02.21
BR_TARBALL   := buildroot-$(BR_VERSION).tar.gz
BR_URL       := https://buildroot.org/downloads
TOP          := $(CURDIR)
BUILD        := $(TOP)/build
BR_DIR       := $(BUILD)/buildroot-$(BR_VERSION)
OUT          := $(BUILD)/output
EXTERNAL     := $(TOP)/br2-external
DEFCONFIG    := dreamcatcher_defconfig
STOCK_IMG    := $(wildcard $(TOP)/backup/dreamcatcher-3.05-*-stock.img)
BR_MAKE      := $(MAKE) -C $(BR_DIR) O=$(OUT) BR2_EXTERNAL=$(EXTERNAL) BR2_DL_DIR=$(BUILD)/dl

.PHONY: all image bootloader buildroot config menuconfig savedefconfig linux-menuconfig clean distclean

all: image

$(BUILD):
	mkdir -p $@

# Download and checksum-verify Buildroot. The SHA256 comes from the release's
# .sign file (we do not check its PGP signature here; see docs/roadmap.md).
$(BR_DIR)/Makefile: | $(BUILD)
	cd $(BUILD) && curl -fLO $(BR_URL)/$(BR_TARBALL) && curl -fLO $(BR_URL)/$(BR_TARBALL).sign
	cd $(BUILD) && grep -E '^SHA256: ' $(BR_TARBALL).sign | awk '{print $$2"  $(BR_TARBALL)"}' | sha256sum -c -
	tar -xzf $(BUILD)/$(BR_TARBALL) -C $(BUILD)

buildroot: $(BR_DIR)/Makefile

bootloader: $(BUILD)/stock-bootloader.bin

# Stock sunxi SPL + U-Boot 2018.09 occupy 8 KiB..448 KiB of the original card.
$(BUILD)/stock-bootloader.bin: | $(BUILD)
	@test -n "$(STOCK_IMG)" || { echo "No backup/dreamcatcher-3.05-*-stock.img found"; exit 1; }
	dd if="$(STOCK_IMG)" of=$@ bs=1024 skip=8 count=1016 status=none

$(OUT)/.config: $(EXTERNAL)/configs/$(DEFCONFIG) | buildroot
	$(BR_MAKE) $(DEFCONFIG)

config: $(OUT)/.config

image: bootloader config
	$(BR_MAKE)

menuconfig savedefconfig linux-menuconfig: config
	$(BR_MAKE) $@

clean:
	rm -rf $(OUT)

distclean:
	rm -rf $(BUILD)
