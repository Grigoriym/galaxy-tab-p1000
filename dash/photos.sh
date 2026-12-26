#!/bin/bash
# Copies the pictures taken with the Camera app to the PC. Those already there are left alone, on the tablet nothing is deleted.
# dash/photos.sh [--wifi] [DIR]   Over the USB cable, or over Wi-Fi. DIR: default ~/Pictures/galaxy-tab
set -euo pipefail
D=$(cd "$(dirname "$0")" && pwd)
HOST=tab
[ "${1:-}" != --wifi ] || { HOST=tab-wifi; shift; }
DIR=${1:-$HOME/Pictures/galaxy-tab}
tab() { ssh -n -F "$D/../port/ssh_config" "$HOST" "$@"; }
mkdir -p "$DIR"
new=0
list=$(tab 'cd /root/photos 2>/dev/null && ls | grep "^photo-[0-9-]*[.]jpg$" || true')
for f in $list; do
	[ ! -e "$DIR/$f" ] || continue
	tab "cat /root/photos/$f" > "$DIR/.$f.part"
	mv "$DIR/.$f.part" "$DIR/$f"
	new=$((new + 1))
done
echo "$new new, $(wc -w <<< "$list") on the tablet, in $DIR"
