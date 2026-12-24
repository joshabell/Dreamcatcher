# Dreamcatcher boot script (compiled to boot.scr by mkimage).
# Root filesystem is mounted read-only; persistent state lives on /data.
setenv bootargs console=ttyS0,115200 root=/dev/mmcblk0p2 rootfstype=ext4 ro rootwait panic=10 quiet loglevel=4
load mmc 0:1 ${kernel_addr_r} zImage
load mmc 0:1 ${fdt_addr_r} sun5i-a13-dreamcatcher.dtb
bootz ${kernel_addr_r} - ${fdt_addr_r}
