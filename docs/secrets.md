# Setting up a new build machine

Some files the build needs are deliberately **not** in this repository. They
live in git-ignored folders:

| Path | What | Required? |
|---|---|---|
| `secrets/authorized_keys` | SSH public key(s) allowed to log in as root | Yes. Without it you cannot log in at all |
| `secrets/root.hash` | Password hash for serial-console login | No |
| `build/stock-bootloader.bin` | Stock sunxi SPL + U-Boot 2018.09 (1016 KiB) | Yes |
| `backup/` | Full image of the original Skylark card | Only to make the bootloader, or to restore stock |

## 1. Clone

```sh
git clone https://github.com/joshabell/Dreamcatcher.git
cd Dreamcatcher
mkdir -m 700 secrets
```

## 2. SSH key (required)

The image accepts only the public keys you put in `secrets/authorized_keys`
at build time. Only **public** keys go here, and you can list several, one
per line.

```sh
ls ~/.ssh/id_ed25519.pub || ssh-keygen -t ed25519   # make a key if this laptop has none
cat ~/.ssh/id_ed25519.pub >> secrets/authorized_keys
chmod 600 secrets/authorized_keys
```

`post-build.sh` copies this file to `/root/.ssh/authorized_keys` in the
image. If the file is missing, the build prints a warning and the device
has no way in.

You don't always need to rebuild to add a key. From a laptop that can
already log in, append the key on the running board instead (this survives
reboots):

```sh
ssh root@10.10.10.10 'cat >> /data/ssh/authorized_keys' < new_laptop_key.pub
```

## 3. Root password (optional)

By default root has **no password**: serial-console login is impossible and
SSH with a key is the only way in. To allow console login (USB
`/dev/ttyACM0` or the UART header), create a hash:

```sh
openssl passwd -6 > secrets/root.hash      # prompts for the password
chmod 600 secrets/root.hash
```

Only the hash goes into the image. SSH stays key-only either way.

## 4. Stock bootloader (required)

The board's DRAM timings are only known to the stock bootloader, so it is
copied into every image (see docs/roadmap.md, phase 2). Get it in **one** of
these ways:

- **From the backup image.** Copy `backup/dreamcatcher-3.05-skylark-5.8-stock.img`
  from wherever you keep it, check it against `backup/SHA256SUMS`, then run
  `make bootloader`.
- **From any card flashed with this OS, or the original card.** The
  bootloader sits raw at 8 KiB on the card. Find the card with `lsblk`, then:
  ```sh
  mkdir -p build
  sudo dd if=/dev/sdX of=build/stock-bootloader.bin bs=1024 skip=8 count=1016
  ```
- **A copy of `build/stock-bootloader.bin`** kept from an earlier build.

Keep the backup image and the bootloader blob somewhere private, such as an
encrypted drive or private storage. Do not commit them.

## 5. Build

```sh
make            # -> build/output/images/sdcard.img
```

## After reflashing a card

The SSH host key is created on first boot and stored in `/data`, so a
freshly flashed card gets a new one. Your laptop will then refuse to
connect ("REMOTE HOST IDENTIFICATION HAS CHANGED"). Clear the old entry
and reconnect:

```sh
ssh-keygen -R 10.10.10.10
```
