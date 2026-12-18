#!/bin/sh
# Stops Linkz and removes the @reboot line that install.sh added.
set -eu

pidfile="$HOME/.local/state/linkz/daemon.pid"
{ crontab -l 2>/dev/null | grep -v '# linkz autostart$' || true; } | crontab -
if [ -f "$pidfile" ]; then
	pkill -F "$pidfile" daemon 2>/dev/null || true
	rm -f "$pidfile"
fi
echo "removed the Linkz autostart"
