#!/bin/sh
# Install the bundled Linkz, or register an existing executable for startup.
# Usage: sh install/freebsd/install.sh [path to installed Linkz]
set -eu

# shellcheck source=install/common/unix.sh
. "$(dirname "$0")/../common/unix.sh"

log="$HOME/.local/state/linkz/linkz.log"
pidfile="$HOME/.local/state/linkz/daemon.pid"

mkdir -p "$(dirname "$log")"
# -r restarts Linkz when it stops, -P records the pid of daemon itself.
start="/usr/sbin/daemon -r -o \"$log\" -P \"$pidfile\" \"$linkz\""
# Replace the line this script added before, keep all others.
{
	crontab -l 2>/dev/null | grep -v '# linkz autostart$' || true
	echo "@reboot $start # linkz autostart"
} | crontab -

# Stop a running copy, then start it now.
if [ -f "$pidfile" ]; then
	pkill -F "$pidfile" daemon 2>/dev/null || true
	sleep 1
fi
daemon -r -o "$log" -P "$pidfile" "$linkz"
echo "added @reboot to your crontab for $linkz; log: $log"
