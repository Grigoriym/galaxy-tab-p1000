#!/bin/bash
# Lets the piano's screen reach the tablet by itself: piano.sh starts and stops together with the piano's service on this PC.
# dash/remote/service.sh [off]   Its log: journalctl --user -u piano-tablet
set -euo pipefail
D=$(cd "$(dirname "$0")" && pwd)
UNIT=${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user/piano-tablet.service
if [ "${1:-}" = off ]; then
	systemctl --user disable --now piano-tablet.service
	rm "$UNIT"
	systemctl --user daemon-reload
	exit
fi
cat > "$UNIT" <<END
[Unit]
Description=The piano's screen on the tablet (galaxy-tab-p1000, dash/remote)
PartOf=chicco-piano.service
After=chicco-piano.service

[Service]
ExecStart="$D/piano.sh"
Restart=on-failure
RestartSec=10

[Install]
WantedBy=chicco-piano.service
END
systemctl --user daemon-reload
systemctl --user enable piano-tablet.service
if systemctl --user -q is-active chicco-piano.service; then systemctl --user restart piano-tablet.service; fi
