#!/bin/sh
# Starts Linkz when the computer boots, through an @reboot line in your
# crontab, and starts it now. daemon(8) runs Linkz in the background and
# restarts it if it stops. Running it again replaces an installed line.
#
# Usage: install.sh [path to Linkz]
# Without a path, it uses the Linkz found on your PATH, else ~/bin/Linkz.
# Linkz reads ~/.config/linkz/config.toml.
set -eu

log="$HOME/.local/state/linkz/linkz.log"
pidfile="$HOME/.local/state/linkz/daemon.pid"
config="$HOME/.config/linkz/config.toml"

linkz=${1:-$(command -v Linkz || echo "$HOME/bin/Linkz")}
case $linkz in
/*) ;;
*) linkz="$PWD/$linkz" ;;
esac
# The path goes into a shell command in the crontab, where % ends the line.
case $linkz in
*[\"\\\$\`%]*)
	echo "error: unsupported character in $linkz" >&2
	exit 1
	;;
esac

if [ ! -x "$linkz" ]; then
	echo "warning: $linkz is missing or not executable; Linkz will not start until it is there" >&2
fi
if [ ! -f "$config" ]; then
	echo "warning: $config is missing; create it with \"Linkz -exampleConfig > $config\" and set linkz_file" >&2
fi

mkdir -p "$(dirname "$log")"
# -r restarts Linkz when it stops, -P records the pid of daemon itself.
start="/usr/sbin/daemon -r -o \"$log\" -P \"$pidfile\" \"$linkz\""
# Replace the line this script added before, keep all others.
{ crontab -l 2>/dev/null | grep -v '# linkz autostart$' || true; echo "@reboot $start # linkz autostart"; } | crontab -

# Stop a running copy, then start it now.
if [ -f "$pidfile" ]; then
	pkill -F "$pidfile" daemon 2>/dev/null || true
	sleep 1
fi
eval "$start"
echo "added @reboot to your crontab for $linkz; log: $log"
