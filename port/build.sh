#!/bin/bash
# Builds $W/out/p1-test.img = shim + zImage + dtb. Flashes nothing.
set -euo pipefail
P=$(cd "$(dirname "$0")" && pwd)
W=${W:-$HOME/firmware/p1-linux}; K=$W/linux-6.18.71; O=$W/build; OUT=$W/out
export ARCH=arm CROSS_COMPILE=$W/toolchain/bin/arm-linux-gnueabi-
mkdir -p "$O" "$OUT"
[ -f "$K/drivers/tty/serial/earlycon-p1fb.c" ] || patch -d "$K" -p1 < "$P/0001-p1-bringup-markers-and-earlycon.patch"
cp "$P/s5pv210-p1.dts" "$K/arch/arm/boot/dts/samsung/"
make -s -C "$K" O="$O" INSTALL_HDR_PATH="$O/uapi" headers_install
for t in p1kexec p1onenand; do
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
file /init $P/init 0755 0 0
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
