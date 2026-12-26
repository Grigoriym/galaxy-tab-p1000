#!/bin/bash
# Makes Alpine on the tablet show a web page at every start. Needs Alpine running, Wi-Fi joined, SSH over the cable.
# Since step 20 the tablet runs dash/ instead; this puts the browser back. port/make-kiosk.sh [URL]   (then restart the tablet: ssh -F port/ssh_config tab reboot)
set -euo pipefail
P=$(cd "$(dirname "$0")" && pwd)
URL=${1:-http://192.168.0.139:34897/d/desk/home?kiosk}
tab() { ssh -F "$P/ssh_config" tab "$@"; }
tar c -C "$P" kiosk kiosk.py kiosk-xorg.conf | tab 'rm -rf /tmp/kiosk-new; mkdir /tmp/kiosk-new; tar x -C /tmp/kiosk-new'
printf '%s\n' "$URL" | tab 'cat > /etc/kiosk-url'
tab 'set -eu
apk add -q xorg-server xf86-video-fbdev xf86-input-evdev xinit webkit2gtk-6.0 python3 py3-gobject3 font-dejavu dbus tzdata
cd /tmp/kiosk-new
install -m 755 kiosk /usr/local/bin/kiosk
install -m 644 kiosk.py /usr/local/bin/kiosk.py
mkdir -p /etc/X11/xorg.conf.d
install -m 644 kiosk-xorg.conf /etc/X11/xorg.conf.d/10-kiosk.conf
dbus-uuidgen --ensure
rc-update -q add ntpd default
sed -i "/^# The page on the screen/d; /usr.local.bin.kiosk/d; /usr.local.bin.dash-start/d" /etc/inittab
sed -i "/^::shutdown/i # The page on the screen (port/make-kiosk.sh)\n::respawn:/bin/sh -c \"sleep 2; exec /usr/local/bin/kiosk\"" /etc/inittab
sync; tail -n 4 /etc/inittab'
