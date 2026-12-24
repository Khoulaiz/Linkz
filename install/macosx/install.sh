#!/bin/sh
# Installs the Linkz LaunchAgent, so Linkz starts at login, and starts it now.
# Running it again replaces an installed agent.
#
# Usage: install.sh [path to Linkz]
# Without a path, it uses the Linkz that Homebrew installed, else the one found
# on your PATH, else ~/bin/Linkz. Linkz reads ~/.config/linkz/config.toml.
set -eu

label=io.github.khoulaiz.linkz
plist="$HOME/Library/LaunchAgents/$label.plist"
domain="gui/$(id -u)"
config="$HOME/.config/linkz/config.toml"

# find_linkz prints where Linkz is: the one Homebrew installed, even if brew or
# its bin directory is not on the PATH, else the first on the PATH.
find_linkz() {
	# In Homebrew's Caskroom, the script belongs to the Homebrew above it.
	here=$(cd "$(dirname "$0")" && pwd -P)
	for prefix in "${here%%/Caskroom/*}" "$(brew --prefix 2>/dev/null)" /opt/homebrew /usr/local; do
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
# Unload an installed agent first; bootstrap refuses a loaded one, also while
# Linkz is still stopping, which takes a few seconds.
launchctl bootout "$domain/$label" 2>/dev/null || true
tries=30
while [ $tries -gt 0 ] && launchctl print "$domain/$label" >/dev/null 2>&1; do
	sleep 1
	tries=$((tries - 1))
done
sed "s|for linkz in [^;]*;|for linkz in \"$linkz\";|" "$(dirname "$0")/$label.plist" >"$plist"
launchctl bootstrap "$domain" "$plist"
echo "installed $plist for $linkz; log: $HOME/Library/Logs/$label.log"
