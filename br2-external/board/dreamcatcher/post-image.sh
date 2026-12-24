#!/bin/sh
# Assembles sdcard.img from the kernel, DTB, boot script, rootfs and bootloader.
set -eu
BOARD_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_DIR="$(cd "$BOARD_DIR/../../.." && pwd)"
BOOTLOADER="${DREAMCATCHER_BOOTLOADER:-$PROJECT_DIR/build/stock-bootloader.bin}"

if [ ! -f "$BOOTLOADER" ]; then
	echo "post-image: bootloader not found at $BOOTLOADER (run 'make bootloader')" >&2
	exit 1
fi
cp "$BOOTLOADER" "$BINARIES_DIR/u-boot-sunxi-with-spl.bin"

# Kconfig silently drops options whose dependencies are unmet (that is how the
# firewall once shipped without nftables inet support). Fail the build instead.
KCONFIG="$(ls -d "$BUILD_DIR"/linux-*/.config 2>/dev/null | grep -v headers | head -n1)"
bad=$(grep -E '^(CONFIG_|# CONFIG_)' "$BOARD_DIR/linux.fragment" | while read -r line; do
	case "$line" in
	"# "*)	opt="${line#\# }"; opt="${opt%% *}"
		if grep -q "^$opt=" "$KCONFIG"; then echo "  $opt should be off"; fi ;;
	*)	if ! grep -qxF "$line" "$KCONFIG"; then echo "  kernel lacks $line"; fi ;;
	esac
done)
if [ -n "$bad" ]; then
	printf 'post-image: linux.fragment not fully applied:\n%s\n' "$bad" >&2
	exit 1
fi

support/scripts/genimage.sh -c "$BOARD_DIR/genimage.cfg"
echo "post-image: SD card image at $BINARIES_DIR/sdcard.img"
