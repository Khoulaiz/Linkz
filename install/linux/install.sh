#!/bin/sh
# Installs the Linkz systemd user service, so Linkz starts when you log in,
# and starts it now. Works on Ubuntu, Debian, Linux Mint and other
# distributions with systemd. Running it again replaces an installed service.
#
# Usage: install.sh [path to Linkz]
# Without a path, it uses the Linkz found on your PATH, else ~/bin/Linkz.
# Linkz reads ~/.config/linkz/config.toml.
set -eu

unit=linkz.service
dir="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
config="$HOME/.config/linkz/config.toml"
log="$HOME/.local/state/linkz/linkz.log"

linkz=${1:-$(command -v Linkz || echo "$HOME/bin/Linkz")}
case $linkz in
/*) ;;
*) linkz="$PWD/$linkz" ;;
esac
# systemd treats % and $ in ExecStart specially, and sed & and |.
case $linkz in
*[\"\\\$%\&\|]*)
	echo "error: unsupported character in $linkz" >&2
	exit 1
	;;
esac

if [ ! -x "$linkz" ]; then
	echo "warning: $linkz is missing or not executable; the service will fail until it is there" >&2
fi
if [ ! -f "$config" ]; then
	echo "warning: $config is missing; create it with \"Linkz -exampleConfig > $config\" and set linkz_file" >&2
fi

if ! systemctl --user show-environment >/dev/null 2>&1; then
	echo "error: no systemd user session; log in to the desktop or over ssh, or run \"sudo loginctl enable-linger $(id -un)\" first" >&2
	exit 1
fi

mkdir -p "$dir" "$(dirname "$log")"
sed "s|\"%h/bin/Linkz\"|\"$linkz\"|" "$(dirname "$0")/$unit" >"$dir/$unit"
systemctl --user daemon-reload
systemctl --user enable "$unit"
systemctl --user restart "$unit"
echo "installed $dir/$unit for $linkz; log: $log"
