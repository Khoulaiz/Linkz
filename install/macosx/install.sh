#!/bin/sh
# Installs the Linkz LaunchAgent, so Linkz starts at login, and starts it now.
# Linkz itself must be at ~/bin/Linkz; it reads ~/.config/linkz/config.toml.
# Running it again replaces an installed agent.
set -eu

label=io.github.khoulaiz.linkz
plist="$HOME/Library/LaunchAgents/$label.plist"
domain="gui/$(id -u)"

if [ ! -x "$HOME/bin/Linkz" ]; then
	echo "warning: $HOME/bin/Linkz is missing or not executable; the agent will fail until it is there" >&2
fi

mkdir -p "$HOME/Library/LaunchAgents" "$HOME/Library/Logs"
# Unload an installed agent first; bootstrap refuses a loaded one.
launchctl bootout "$domain/$label" 2>/dev/null || true
cp "$(dirname "$0")/$label.plist" "$plist"
launchctl bootstrap "$domain" "$plist"
echo "installed $plist; log: $HOME/Library/Logs/$label.log"
