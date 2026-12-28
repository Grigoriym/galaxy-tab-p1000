#!/bin/bash
# The piano on the tablet. Open Remote on the tablet, before or after.
# dash/remote/piano.sh [--demo] [--picture] [HOST]   Default: the tablet over Wi-Fi. 172.16.42.1 is the USB cable. The piano's service must run
# on this PC; --demo: made-up values instead, no piano; --picture: the
# piano's own screen instead of the tablet's layout. PIANO=DIR: where esp32-piano is
set -euo pipefail
D=$(cd "$(dirname "$0")" && pwd)
M=${PIANO:-$D/../../../esp32-piano}/main
HOW=()
while [[ "${1:-}" == --* ]]; do HOW+=("$1"); shift; done
HOST=${1:-$(ssh -G -F "$D/../../port/ssh_config" tab-wifi | sed -n 's/^hostname //p')}
mkdir -p "$D/../out"
gcc -std=gnu17 -O2 -Wall -Wextra -Wno-format-truncation -I "$M" -o "$D/../out/piano" "$D/piano.c" "$M"/{ui,ui_wire,canvas,font,font_data,chord}.c -lm
exec "$D/../out/piano" "${HOW[@]}" "$HOST"
