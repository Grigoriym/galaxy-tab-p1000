#!/bin/bash
# Switches on the way to the speakers in the tablet's sound chip and keeps it for every start. Needs kernel #42 or newer.
# port/sound-setup.sh [--wifi] [VOLUME]   0-63; default 57, which is 0 dB. Samsung uses 62
set -euo pipefail
P=$(cd "$(dirname "$0")" && pwd)
HOST=tab
[ "${1:-}" != --wifi ] || { HOST=tab-wifi; shift; }
V=${1:-57}
[[ $V =~ ^[0-9]+$ ]] && [ "$V" -le 63 ] || { echo "volume: 0 to 63"; exit 1; }
ssh -F "$P/ssh_config" "$HOST" "V=$V sh -s" <<'T'
set -eu
[ -e /proc/asound/card0 ] || { echo "this kernel has no sound"; exit 1; }
apk info -e alsa-utils alsa-utils-openrc >/dev/null || apk add -q alsa-utils alsa-utils-openrc
s() { amixer -q cset name="$1" "$2"; }
for c in "DAC1 Switch" "DAC1L Mixer AIF1.1 Switch" "DAC1R Mixer AIF1.1 Switch" "SPKL DAC1 Switch" "SPKR DAC1 Switch" \
	"SPKL Boost SPKL Switch" "SPKR Boost SPKR Switch" "Speaker Switch" "Speakers Switch"; do s "$c" on; done
s "Speaker Mixer Volume" 3
s "Speaker Boost Volume" 0
s "Speaker Volume" "$V"
alsactl store
rc-update -q add alsa default
sync
echo "speakers on, volume $V, kept for the next start"
T
