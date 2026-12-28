#!/bin/bash
# Puts Alpine on the SD card IN THE TABLET. Erases that card, nothing else: it refuses anything but an SD card.
# Needs our kernel, not running from that card (the initramfs, or Alpine on the internal storage), and SSH.
# port/make-alpine.sh --erase-sd
set -euo pipefail
P=$(cd "$(dirname "$0")" && pwd)
W=${W:-$HOME/firmware/p1-linux}; A=$W/alpine
U=https://dl-cdn.alpinelinux.org/alpine/latest-stable/releases/armv7
[ "${1:-}" = --erase-sd ] || { sed -n '2,4s/^# //p' "$0"; exit 1; }
mkdir -p "$A"
read -r F SUM < <(curl -fsS "$U/latest-releases.yaml" |
	awk '/^-/{m=0} /flavor: alpine-minirootfs$/{m=1} m&&$1=="file:"{f=$2} m&&$1=="sha256:"{print f,$2}')
[ -f "$A/$F" ] || curl -fsS -o "$A/$F" "$U/$F"
echo "$SUM  $A/$F" | sha256sum -c
tab() { ssh -F "$P/ssh_config" "$@"; }
tab tab "date -u -s '$(date -u '+%F %T')'"
tab tab 'cat > /tmp/alpine.tar.gz' < "$A/$F"
tab tab 'cat > /tmp/udhcpd.conf' < "$P/udhcpd.conf"
tab tab 'cat > /tmp/wifi-join' < "$P/wifi-join"
# The tablet has no internet: apk goes through this SSH connection. Packages are signed, so http is fine
tab -o ExitOnForwardFailure=yes -R 8080:dl-cdn.alpinelinux.org:80 tab 'sh -s' < "$P/alpine-install.sh"
