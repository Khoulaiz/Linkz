#!/bin/sh
# Install the bundled Linkz, or register an existing executable for startup.
# Usage: sh install/macosx/install.sh [path to installed Linkz]
set -eu

# shellcheck source=install/common/unix.sh
. "$(dirname "$0")/../common/unix.sh"

label=io.github.khoulaiz.linkz
plist="$HOME/Library/LaunchAgents/$label.plist"
domain="gui/$(id -u)"

mkdir -p "$HOME/Library/LaunchAgents" "$HOME/Library/Logs"
# Unload an installed agent first; bootstrap refuses a loaded one, also while
# Linkz is still stopping, which takes a few seconds.
launchctl bootout "$domain/$label" 2>/dev/null || true
tries=30
while [ $tries -gt 0 ] && launchctl print "$domain/$label" >/dev/null 2>&1; do
	sleep 1
	tries=$((tries - 1))
done
sed "s|for linkz in [^;]*;|for linkz in \"$linkz\";|" "$here/$label.plist" >"$plist"
launchctl bootstrap "$domain" "$plist"
echo "installed $plist for $linkz; log: $HOME/Library/Logs/$label.log"
