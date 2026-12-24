# Read-only probes for the on-board SX1280 and RFFC5072. Build with the
# Buildroot cross toolchain (after `make` at the top level), then copy to the
# board and run as root. Neither program transmits or writes a radio register.
#
#   make -C tools/radio-probe
#   scp tools/radio-probe/sx1280probe tools/radio-probe/rffcprobe root@10.10.10.10:/tmp/
#   ssh root@10.10.10.10 'gpioset gpiochip0 115=0; gpioset gpiochip0 115=1; /tmp/sx1280probe; /tmp/rffcprobe 0x00 0x01 0x1d'
CC := ../../build/output/host/bin/arm-linux-gcc

all: sx1280probe rffcprobe
sx1280probe: sx1280probe.c
	$(CC) -O2 -Wall -o $@ $<
rffcprobe: rffcprobe.c
	$(CC) -O2 -Wall -o $@ $< -lgpiod
clean:
	rm -f sx1280probe rffcprobe
.PHONY: all clean
