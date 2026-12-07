#!/bin/sh
# Restarts Linkz, e.g. after copying a new build to ~/bin/Linkz.
# Run install.sh first.
set -eu

label=io.github.khoulaiz.linkz
launchctl kickstart -k "gui/$(id -u)/$label"
echo "restarted $label; log: $HOME/Library/Logs/$label.log"
