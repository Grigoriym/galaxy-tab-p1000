#!/bin/bash
# Builds $W/out/p1-test.img = shim + zImage + dtb. Flashes nothing.
set -euo pipefail
P=$(cd "$(dirname "$0")" && pwd)
W=${W:-$HOME/firmware/p1-linux}; K=$W/linux-6.18.71; O=$W/build; OUT=$W/out; R=$W/ssh/root
export ARCH=arm CROSS_COMPILE=$W/toolchain/bin/arm-linux-gnueabi-
mkdir -p "$O" "$OUT"
[ -f "$K/drivers/tty/serial/earlycon-p1fb.c" ] || patch -d "$K" -p1 < "$P/0001-p1-bringup-markers-and-earlycon.patch"
grep -q 'ALIAS(DOUT_DMC0, NULL, "sclk_dmc0")' "$K/drivers/clk/samsung/clk-s5pv210.c" ||
	patch -d "$K" -p1 < "$P/0002-s5pv210-sclk-dmc0-after-divider.patch"
! grep -q 'mmc_busclk.3' "$K/arch/arm/boot/dts/samsung/s5pv210.dtsi" ||
	patch -d "$K" -p1 < "$P/0003-s5pv210-sdhci3-bus-clock.patch"
[ -f "$K/drivers/gpu/drm/panel/panel-samsung-cmc623.c" ] || patch -d "$K" -p1 < "$P/0004-cmc623-panel.patch"
grep -q has_mdnie_path "$K/drivers/gpu/drm/exynos/exynos_drm_fimd.c" ||
	patch -d "$K" -p1 < "$P/0005-s5pv210-fimd-bypass-mdnie.patch"
[ -f "$K/drivers/leds/leds-p1-keys.c" ] || patch -d "$K" -p1 < "$P/0006-touch-key-light.patch"
[ -f "$K/drivers/media/i2c/s5k6aa.c" ] || patch -d "$K" -p1 < "$P/0007-s5k6aa-camera.patch"
grep -q 'sel->target == V4L2_SEL_TGT_CROP' "$K/drivers/media/platform/samsung/exynos4-is/fimc-capture.c" ||
	patch -d "$K" -p1 < "$P/0008-fimc-selection-state.patch"
[ -f "$K/drivers/pmdomain/samsung/s5pv210-pm-domains.c" ] ||
	patch -d "$K" -p1 < "$P/0009-s5pv210-camera-power-domain.patch"
grep -q 'not the one that failed' "$K/drivers/media/platform/samsung/exynos4-is/media-dev.c" ||
	patch -d "$K" -p1 < "$P/0010-fimc-failed-start.patch"
[ -f "$K/sound/soc/samsung/p1_wm8994.c" ] || patch -d "$K" -p1 < "$P/0011-p1-wm8994-sound.patch"
grep -q "off_on_delay = 130000" "$K/drivers/regulator/wm8994-regulator.c" ||
	patch -d "$K" -p1 < "$P/0012-wm8994-power-delays.patch"
grep -q '38307, 76614' "$K/drivers/iio/accel/bma180.c" || patch -d "$K" -p1 < "$P/0013-bma023-scale.patch"
cp "$P/s5pv210-p1.dts" "$K/arch/arm/boot/dts/samsung/"
make -s -C "$K" O="$O" INSTALL_HDR_PATH="$O/uapi" headers_install
for t in p1kexec p1onenand p1regs; do
	"${CROSS_COMPILE}gcc" -Os -Wall -marm -march=armv7-a -static -nostdlib -ffreestanding -fno-stack-protector \
		-I"$O/uapi/include" -o "$OUT/$t" "$P/$t.c"
done
cat > "$OUT/initramfs.list" <<L
dir /bin 0755 0 0
dir /dev 0755 0 0
nod /dev/console 0600 0 0 c 5 1
nod /dev/tty0 0600 0 0 c 4 0
file /bin/busybox $W/initramfs/bin/busybox.static 0755 0 0
file /bin/p1kexec $OUT/p1kexec 0755 0 0
file /bin/p1regs $OUT/p1regs 0755 0 0
file /init $P/init 0755 0 0
# SSH: see port/fetch-ssh.sh. The host key is fixed, so the PC knows the tablet again
dir /lib 0755 0 0
file /lib/ld-musl-armhf.so.1 $R/lib/ld-musl-armhf.so.1 0755 0 0
slink /lib/libc.musl-armv7.so.1 ld-musl-armhf.so.1 0777 0 0
file /lib/libz.so.1 $R/usr/lib/libz.so.1 0755 0 0
file /lib/libskarnet.so.2.16 $R/usr/lib/libskarnet.so.2.16 0755 0 0
file /lib/libutmps.so.0.1 $R/usr/lib/libutmps.so.0.1 0755 0 0
file /bin/dropbear $R/usr/sbin/dropbear 0755 0 0
file /bin/busybox-extras $R/bin/busybox-extras 0755 0 0
dir /etc 0755 0 0
file /etc/passwd $P/passwd 0644 0 0
file /etc/udhcpd.conf $P/udhcpd.conf 0644 0 0
file /etc/host_ed25519 $W/ssh/host_ed25519 0600 0 0
# Wi-Fi and Bluetooth: the drivers are built in and ask for these before the SD card is there. Not ours to publish
dir /lib/firmware 0755 0 0
dir /lib/firmware/brcm 0755 0 0
file /lib/firmware/brcm/brcmfmac4329-sdio.bin $W/wifi/brcmfmac4329-sdio.bin 0644 0 0
file /lib/firmware/brcm/brcmfmac4329-sdio.txt $W/wifi/brcmfmac4329-sdio.txt 0644 0 0
file /lib/firmware/brcm/BCM4329B1.hcd $W/wifi/BCM4329B1.hcd 0644 0 0
dir /root 0700 0 0
dir /root/.ssh 0700 0 0
file /root/.ssh/authorized_keys $W/ssh/id_ed25519.pub 0600 0 0
L
cd "$K"
make -s O="$O" s5pv210_defconfig
( cat "$P/config.fragment"; echo "CONFIG_INITRAMFS_SOURCE=\"$OUT/initramfs.list\"" ) > "$OUT/fragment"
./scripts/kconfig/merge_config.sh -m -O "$O" "$O/.config" "$OUT/fragment" > "$OUT/merge.log"
make -s O="$O" olddefconfig
# every wanted option must have survived
grep -E '^CONFIG' "$OUT/fragment" | while read -r l; do grep -qxF "$l" "$O/.config" || echo "NOT SET: $l"; done
make -s O="$O" -j"$(nproc)" zImage samsung/s5pv210-p1.dtb
cat "$O/arch/arm/boot/zImage" "$O/arch/arm/boot/dts/samsung/s5pv210-p1.dtb" > "$OUT/payload"
SZ=$((4096 + $(stat -c %s "$OUT/payload")))
"${CROSS_COMPILE}gcc" -c -Wa,--defsym,image_size=$SZ -o "$OUT/shim.o" "$P/shim.S"
"${CROSS_COMPILE}ld" -Ttext=0 -o "$OUT/shim.elf" "$OUT/shim.o"
"${CROSS_COMPILE}objcopy" -O binary -j .text "$OUT/shim.elf" "$OUT/shim.bin"
[ "$(stat -c %s "$OUT/shim.bin")" = 4096 ]
cat "$OUT/shim.bin" "$OUT/payload" > "$OUT/p1-test.img"
[ "$(stat -c %s "$OUT/p1-test.img")" -lt $((7680*1024)) ]
ls -l "$OUT/p1-test.img"
