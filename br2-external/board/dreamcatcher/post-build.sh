#!/bin/sh
# Runs after packages are installed into $TARGET_DIR, before images are made.
set -eu
TARGET_DIR="$1"
BOARD_DIR="$(cd "$(dirname "$0")" && pwd)"
SECRETS_DIR="$(cd "$BOARD_DIR/../../.." && pwd)/secrets"

# 1. Root account: never a blank password.
#    secrets/root.hash (optional) = a crypt(3) hash, e.g. from `openssl passwd -6`.
#    Without it root has no password at all (key-only SSH, no console login).
if [ -f "$SECRETS_DIR/root.hash" ]; then
	HASH="$(tr -d '\n' < "$SECRETS_DIR/root.hash")"
else
	HASH='*'
	echo "post-build: no secrets/root.hash - root console login disabled" >&2
fi
sed -i "s|^root:[^:]*:|root:${HASH}:|" "$TARGET_DIR/etc/shadow"

# 2. SSH public keys for root.
install -d -m 0700 "$TARGET_DIR/root/.ssh"
if [ -f "$SECRETS_DIR/authorized_keys" ]; then
	install -m 0600 "$SECRETS_DIR/authorized_keys" "$TARGET_DIR/root/.ssh/authorized_keys"
else
	echo "post-build: WARNING no secrets/authorized_keys - you will not be able to SSH in" >&2
fi

# 3. Login console on the USB serial gadget (ttyGS0) as well as the UART.
grep -q '^ttyGS0::' "$TARGET_DIR/etc/inittab" || \
	sed -i '/# GENERIC_SERIAL$/a ttyGS0::respawn:/sbin/getty -L ttyGS0 115200 vt100' "$TARGET_DIR/etc/inittab"

# 4. Mount point for persistent storage.
install -d -m 0755 "$TARGET_DIR/data"

# 5. Image identity.
echo "BUILD_DATE=$(date -u +%Y-%m-%dT%H:%MZ)" >> "$TARGET_DIR/etc/os-release"

# 6. Things that must be writable on a read-only root are redirected to /data.
rm -rf "$TARGET_DIR/var/lib/seedrng"
ln -sfn /data/var/lib/seedrng "$TARGET_DIR/var/lib/seedrng"

# 7. Drop package init scripts we replace or do not want.
rm -f "$TARGET_DIR/etc/init.d/S50dropbear"
