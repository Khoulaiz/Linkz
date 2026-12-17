#!/bin/sh
# Installs the Linkz LaunchAgent, so Linkz starts at login, and starts it now.
# Running it again replaces an installed agent.
#
# Usage: install.sh [path to Linkz]
# Without a path, it uses the Linkz found on your PATH, else ~/bin/Linkz.
# Homebrew installs Linkz as $(brew --prefix)/bin/Linkz, which stays the same
# across upgrades. Linkz reads ~/.config/linkz/config.toml.
set -eu

label=io.github.khoulaiz.linkz
plist="$HOME/Library/LaunchAgents/$label.plist"
domain="gui/$(id -u)"
config="$HOME/.config/linkz/config.toml"

linkz=${1:-$(command -v Linkz || echo "$HOME/bin/Linkz")}
case $linkz in
/*) ;;
*) linkz="$PWD/$linkz" ;;
esac
# The path goes into a shell command inside the plist's XML.
case $linkz in
*[\"\\\$\`\&\<\>\|]*)
	echo "error: unsupported character in $linkz" >&2
	exit 1
	;;
esac

if [ ! -x "$linkz" ]; then
	echo "warning: $linkz is missing or not executable; the agent will fail until it is there" >&2
fi
if [ ! -f "$config" ]; then
	echo "warning: $config is missing; create it with \"Linkz -exampleConfig > $config\" and set linkz_file" >&2
fi

mkdir -p "$HOME/Library/LaunchAgents" "$HOME/Library/Logs"
# Unload an installed agent first; bootstrap refuses a loaded one.
launchctl bootout "$domain/$label" 2>/dev/null || true
sed "s|\"\$HOME/bin/Linkz\"|\"$linkz\"|" "$(dirname "$0")/$label.plist" >"$plist"
launchctl bootstrap "$domain" "$plist"
echo "installed $plist for $linkz; log: $HOME/Library/Logs/$label.log"
