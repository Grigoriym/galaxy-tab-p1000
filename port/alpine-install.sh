# Runs on the tablet, sent by port/make-alpine.sh
set -eu
D=
for b in /sys/block/mmcblk*; do
	[ "$(cat "$b/device/type" 2>/dev/null)" = SD ] && D=/dev/${b##*/}
done
[ -n "$D" ] || { echo "no SD card"; exit 1; }
! grep -q "^${D}" /proc/mounts || { echo "$D is in use"; exit 1; }
# The SSH host key: in the initramfs, or in Alpine when that runs from the internal storage. Checked before erasing
K=/etc/host_ed25519
[ -f "$K" ] || K=/etc/dropbear/dropbear_ed25519_host_key
[ -f "$K" ] && [ -f /root/.ssh/authorized_keys ] || { echo "no SSH keys to copy"; exit 1; }
echo "SD card: $D, $(($(cat "/sys/block/${D##*/}/size") / 2048)) MB"
export http_proxy=http://127.0.0.1:8080
R=/tmp/alpine M=/tmp/card
umount "$R/dev" 2>/dev/null || true
rm -rf "$R"; mkdir -p "$R" "$M"
tar xzf /tmp/alpine.tar.gz -C "$R"
sed -i 's/^https:/http:/' "$R/etc/apk/repositories"
mount --bind /dev "$R/dev"
chroot "$R" apk add -q e2fsprogs

# One Linux partition, from 1 MB to the end
printf 'o\nn\np\n1\n2048\n\nw\n' | fdisk -u "$D" >/dev/null 2>&1 || true
sleep 2
[ -b "${D}p1" ] || { echo "no ${D}p1"; exit 1; }
[ "$(cat "/sys/class/block/${D##*/}p1/start")" = 2048 ] || { echo "the kernel still has the old partition table"; exit 1; }
chroot "$R" mkfs.ext4 -q -F -L tabroot "${D}p1"
umount "$R/dev"
mount -t ext4 "${D}p1" "$M"
cp -a "$R/." "$M/"
rm -rf "$R"

mount --bind /dev "$M/dev"
mount -t proc proc "$M/proc"
chroot "$M" apk add -q alpine-base e2fsprogs e2fsprogs-extra dropbear dropbear-openrc busybox-extras tzdata wpa_supplicant wpa_supplicant-openrc iw
umount "$M/proc" "$M/dev"

echo galaxy-tab > "$M/etc/hostname"
cat > "$M/etc/fstab" <<'F'
LABEL=tabroot / ext4 rw,noatime 0 1
tmpfs /tmp tmpfs nosuid,nodev 0 0
F
cat > "$M/etc/network/interfaces" <<'F'
auto lo
iface lo inet loopback

# The USB cable. The PC gets .2 from udhcpd (/etc/inittab)
auto usb0
iface usb0 inet static
	address 172.16.42.1
	netmask 255.255.255.0
F
sed 's|/tmp/leases|/run/udhcpd.leases|' /tmp/udhcpd.conf > "$M/etc/udhcpd.conf"
cat > "$M/etc/inittab" <<'F'
::sysinit:/sbin/openrc sysinit
::sysinit:/sbin/openrc boot
::wait:/sbin/openrc default
# Root shell on the USB cable's serial port, without a password: for port/tabsh
ttyGS0::respawn:-/bin/sh
::respawn:/bin/sh -c 'sleep 1; : > /run/udhcpd.leases; exec busybox-extras udhcpd -f /etc/udhcpd.conf'
# Wi-Fi address, whenever there is a connection (wifi-join sets up the network)
::respawn:/sbin/udhcpc -f -i wlan0 -t 5 -T 3 -A 10 -x hostname:galaxy-tab
::shutdown:/sbin/openrc shutdown
F
# Key login only, same host key as in the initramfs
echo 'DROPBEAR_OPTS="-s"' > "$M/etc/conf.d/dropbear"
mkdir -p "$M/etc/dropbear" "$M/root/.ssh"
cp "$K" "$M/etc/dropbear/dropbear_ed25519_host_key"
cp /root/.ssh/authorized_keys "$M/root/.ssh/"
chmod 700 "$M/root/.ssh"; chmod 600 "$M/root/.ssh/authorized_keys" "$M/etc/dropbear/dropbear_ed25519_host_key"
cp /bin/p1kexec /bin/p1regs "$M/bin/"
# For Wi-Fi and Bluetooth when their drivers start again later: the initramfs is gone then
mkdir -p "$M/lib/firmware"
cp -a /lib/firmware/brcm "$M/lib/firmware/"
install -m 755 /tmp/wifi-join "$M/usr/bin/wifi-join"
rl() { l=$1; shift; for s; do chroot "$M" rc-update -q add "$s" "$l"; done; }
rl sysinit devfs dmesg
rl boot bootmisc fsck root localmount hostname hwclock networking seedrng sysctl syslog
rl default dropbear local wpa_supplicant
rl shutdown killprocs mount-ro savecache
hwclock -w -u || echo "hwclock failed"
df -h "$M" | tail -n 1
umount "$M"
sync
echo "Alpine is on ${D}p1"
