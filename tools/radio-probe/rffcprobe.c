/* Read-only RFFC5071/5072 probe: bit-bang a register read (same protocol as HackRF's rffc5071_spi.c).
 * Pins (sysfs/gpiochip0 lines, from Othernet's Dreamcatcher-Packet-Tester):
 * SDATA 133 (PE5), SCLK 134 (PE6), ENX 135 (PE7), RESETX 136 (PE8). No register is written. */
#include <gpiod.h>
#include <stdio.h>
#include <stdlib.h>
#include <unistd.h>
static struct gpiod_line *sd, *ck, *en, *rs;
static void clk(void) { gpiod_line_set_value(ck, 1); usleep(2); gpiod_line_set_value(ck, 0); usleep(2); }
static unsigned rd(unsigned reg) {
	gpiod_line_request_output(sd, "rffc", 0);
	gpiod_line_set_value(en, 1); clk(); clk();
	gpiod_line_set_value(en, 0);
	unsigned hdr = 0x80 | (reg & 0x7f);		/* 9 bits: dummy 0, read=1, 7-bit address */
	for (int i = 8; i >= 0; i--) { gpiod_line_set_value(sd, (hdr >> i) & 1); usleep(2); clk(); }
	gpiod_line_release(sd); gpiod_line_request_input(sd, "rffc");
	clk();					/* turnaround */
	unsigned v = 0;
	for (int i = 0; i < 16; i++) { gpiod_line_set_value(ck, 1); usleep(2); gpiod_line_set_value(ck, 0); usleep(2);
		v = (v << 1) | (gpiod_line_get_value(sd) & 1); }
	gpiod_line_set_value(en, 1); clk();
	gpiod_line_release(sd);
	return v;
}
int main(int argc, char **argv) {
	struct gpiod_chip *c = gpiod_chip_open("/dev/gpiochip0");
	if (!c) { perror("chip"); return 1; }
	sd = gpiod_chip_get_line(c, 133); ck = gpiod_chip_get_line(c, 134);
	en = gpiod_chip_get_line(c, 135); rs = gpiod_chip_get_line(c, 136);
	if (gpiod_line_request_output(ck, "rffc", 0) || gpiod_line_request_output(en, "rffc", 1) ||
	    gpiod_line_request_output(rs, "rffc", 1)) { perror("request"); return 1; }
	usleep(10000);
	for (int i = 1; i < argc; i++) { unsigned r = strtoul(argv[i], 0, 0); printf("reg 0x%02x = 0x%04x\n", r, rd(r)); }
	return 0;
}
