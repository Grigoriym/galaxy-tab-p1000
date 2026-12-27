#!/bin/bash
# Puts out/dash (dash/build.sh) on the tablet and shows it, now and at every start, instead of the browser.
# dash/install.sh [--wifi] [URL]   Over the USB cable, or over Wi-Fi. Leaves the tablet's settings as they are. Needs Alpine running, Wi-Fi joined. Back to the browser: port/make-kiosk.sh
set -euo pipefail
D=$(cd "$(dirname "$0")" && pwd)
HOST=tab
[ "${1:-}" != --wifi ] || { HOST=tab-wifi; shift; }
URL=${1:-http://192.168.0.139:34897/d/desk/home}
tab() { ssh -F "$D/../port/ssh_config" "$HOST" "$@"; }
tar c -C "$D" dash-start last-start -C out dash | tab 'rm -rf /tmp/dash-new; mkdir /tmp/dash-new; tar x -C /tmp/dash-new'
printf '%s\n' "$URL" | tab 'cat > /etc/dash-url'
tab 'set -eu
cd /tmp/dash-new
for f in dash dash-start; do
	install -m 755 $f /usr/local/bin/$f.new
	mv /usr/local/bin/$f.new /usr/local/bin/$f
done
rc-update -q add ntpd default
# Why it started (dash/last-start), and a restart by itself after a crash (5 s) or when it hangs (watchdog, 30 s)
install -m 755 last-start /etc/local.d/last-start.start
rc-update -q add local default
printf "kernel.panic = 5\nkernel.panic_on_oops = 1\n" > /etc/sysctl.d/crash.conf
sysctl -q -p /etc/sysctl.d/crash.conf
sed -i "/^# The page on the screen/d; /usr.local.bin.kiosk/d; /usr.local.bin.dash-start/d; /^# Restarts the tablet/d; /sbin.watchdog/d" /etc/inittab
sed -i "/^::shutdown/i # The page on the screen (dash/install.sh)\n::respawn:/bin/sh -c \"sleep 2; exec /usr/local/bin/dash-start\"" /etc/inittab
sed -i "/^::shutdown/i # Restarts the tablet when it hangs (dash/install.sh)\n::respawn:/sbin/watchdog -F -T 30 -t 10 /dev/watchdog" /etc/inittab
sync; tail -n 6 /etc/inittab
kill -HUP 1
pkill xinit || true
pkill -x dash || true'
