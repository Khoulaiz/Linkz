#!/bin/sh
# Install the bundled Linkz, or register an existing executable for startup.
# Usage: sh install/linux/install.sh [path to installed Linkz]
set -eu

if ! systemctl --user show-environment >/dev/null 2>&1; then
	echo "error: no systemd user session; log in to the desktop or over ssh, or run \"sudo loginctl enable-linger $(id -un)\" first" >&2
	exit 1
fi

# shellcheck source=install/common/unix.sh
. "$(dirname "$0")/../common/unix.sh"

unit=linkz.service
dir="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
log="$HOME/.local/state/linkz/linkz.log"

mkdir -p "$dir" "$(dirname "$log")"
sed "s|^ExecStart=.*|ExecStart=\"$linkz\"|" "$here/$unit" >"$dir/$unit"
systemctl --user daemon-reload
systemctl --user enable "$unit"
systemctl --user restart "$unit"
echo "installed $dir/$unit for $linkz; log: $log"
