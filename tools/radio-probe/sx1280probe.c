/* Read-only SX1280 probe: GetStatus (0xC0) and ReadRegister 0x0153 (firmware version). No TX. */
#include <fcntl.h>
#include <linux/spi/spidev.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <sys/ioctl.h>
#include <unistd.h>

static int xfer(int fd, uint8_t *tx, uint8_t *rx, int n) {
	struct spi_ioc_transfer t; memset(&t, 0, sizeof t);
	t.tx_buf = (uintptr_t)tx; t.rx_buf = (uintptr_t)rx; t.len = n;
	t.speed_hz = 1000000; t.bits_per_word = 8;
	return ioctl(fd, SPI_IOC_MESSAGE(1), &t);
}
int main(void) {
	int fd = open("/dev/spidev2.0", O_RDWR);
	if (fd < 0) { perror("open"); return 1; }
	uint8_t mode = SPI_MODE_0; ioctl(fd, SPI_IOC_WR_MODE, &mode);
	uint8_t tx[6] = {0xC0, 0}, rx[6] = {0};
	if (xfer(fd, tx, rx, 2) < 0) { perror("spi"); return 1; }
	printf("GetStatus: 0x%02x (circuit mode %d, cmd status %d)\n", rx[1], (rx[1] >> 5) & 7, (rx[1] >> 2) & 7);
	uint8_t t2[6] = {0x19, 0x01, 0x53, 0, 0, 0}; memset(rx, 0, 6);
	if (xfer(fd, t2, rx, 6) < 0) { perror("spi"); return 1; }
	printf("Firmware version reg 0x0153: 0x%02x%02x\n", rx[4], rx[5]);
	return 0;
}
