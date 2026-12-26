#!/bin/bash
# Puts out/dash (dash/build.sh) on the tablet and shows it, now and at every start, instead of the browser.
# dash/install.sh [--wifi] [URL]   Over the USB cable, or over Wi-Fi. Leaves the tablet's settings as they are. Needs Alpine running, Wi-Fi joined. Back to the browser: port/make-kiosk.sh
set -euo pipefail
D=$(cd "$(dirname "$0")" && pwd)
HOST=tab
[ "${1:-}" != --wifi ] || { HOST=tab-wifi; shift; }
URL=${1:-http://192.168.0.139:34897/d/desk/home}
tab() { ssh -F "$D/../port/ssh_config" "$HOST" "$@"; }
tar c -C "$D" dash-start -C out dash | tab 'rm -rf /tmp/dash-new; mkdir /tmp/dash-new; tar x -C /tmp/dash-new'
printf '%s\n' "$URL" | tab 'cat > /etc/dash-url'
tab 'set -eu
cd /tmp/dash-new
for f in dash dash-start; do
	install -m 755 $f /usr/local/bin/$f.new
	mv /usr/local/bin/$f.new /usr/local/bin/$f
done
rc-update -q add ntpd default
sed -i "/^# The page on the screen/d; /usr.local.bin.kiosk/d; /usr.local.bin.dash-start/d" /etc/inittab
sed -i "/^::shutdown/i # The page on the screen (dash/install.sh)\n::respawn:/bin/sh -c \"sleep 2; exec /usr/local/bin/dash-start\"" /etc/inittab
sync; tail -n 4 /etc/inittab
kill -HUP 1
pkill xinit || true
pkill -x dash || true'
