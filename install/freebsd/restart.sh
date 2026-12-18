#!/bin/sh
# Restarts Linkz, e.g. after copying a new build to ~/bin/Linkz.
# Run install.sh first. daemon(8) starts Linkz again when it stops.
set -eu

pkill -U "$(id -u)" -x Linkz
echo "restarted Linkz; log: $HOME/.local/state/linkz/linkz.log"
