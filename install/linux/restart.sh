#!/bin/sh
# Restarts Linkz, e.g. after copying a new build to ~/bin/Linkz.
# Run install.sh first.
set -eu

systemctl --user restart linkz.service
echo "restarted linkz.service; log: $HOME/.local/state/linkz/linkz.log"
