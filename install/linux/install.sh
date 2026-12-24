#!/bin/sh
# Installs the Linkz systemd user service, so Linkz starts when you log in,
# and starts it now. Works on Ubuntu, Debian, Linux Mint and other
# distributions with systemd. Running it again replaces an installed service.
#
# Usage: install.sh [path to Linkz]
# Without a path, it uses the Linkz that Homebrew installed, else the one found
# on your PATH, else ~/bin/Linkz. Linkz reads ~/.config/linkz/config.toml.
set -eu

unit=linkz.service
dir="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
config="$HOME/.config/linkz/config.toml"
log="$HOME/.local/state/linkz/linkz.log"

# find_linkz prints where Linkz is: the one Homebrew installed, even if brew or
# its bin directory is not on the PATH, else the first on the PATH.
find_linkz() {
	# In Homebrew's Caskroom, the script belongs to the Homebrew above it.
	here=$(cd "$(dirname "$0")" && pwd -P)
	for prefix in "${here%%/Caskroom/*}" "$(brew --prefix 2>/dev/null)" /home/linuxbrew/.linuxbrew; do
		if [ -x "$prefix/bin/Linkz" ]; then
			echo "$prefix/bin/Linkz"
			return
		fi
	done
	command -v Linkz || echo "$HOME/bin/Linkz"
}

linkz=${1:-$(find_linkz)}
case $linkz in
/*) ;;
*) linkz="$PWD/$linkz" ;;
esac
# A path in the Caskroom is gone after an upgrade; Homebrew's link to it stays.
case $linkz in
*/Caskroom/linkz/*/Linkz) linkz="${linkz%%/Caskroom/*}/bin/Linkz" ;;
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
sed "s|^ExecStart=.*|ExecStart=\"$linkz\"|" "$(dirname "$0")/$unit" >"$dir/$unit"
systemctl --user daemon-reload
systemctl --user enable "$unit"
systemctl --user restart "$unit"
echo "installed $dir/$unit for $linkz; log: $log"
