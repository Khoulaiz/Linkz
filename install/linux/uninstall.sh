#!/bin/sh
# Stops Linkz and removes the systemd user service that install.sh added.
set -eu

unit=linkz.service
systemctl --user disable --now "$unit" 2>/dev/null || true
rm -f "${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user/$unit"
systemctl --user daemon-reload
echo "removed the Linkz autostart"
