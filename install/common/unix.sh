# Sourced by the three Unix installers. An explicit path or a Homebrew
# installation only needs startup registration.
here=$(CDPATH='' cd "$(dirname "$0")" && pwd -P)
platform=${here##*/}
config="$HOME/.config/linkz/config.toml"

add_to_path() {
	case ":$PATH:" in
	*":$HOME/$1:"*) return ;;
	esac

	# Keep the variables literal for the login shell.
	line="export PATH=\"\$PATH:\$HOME/$1\""
	case ${SHELL:-/bin/sh} in
	*/zsh) profile="${ZDOTDIR:-$HOME}/.zprofile" ;;
	*/bash)
		for profile in "$HOME/.bash_profile" "$HOME/.bash_login" "$HOME/.profile"; do
			[ ! -f "$profile" ] || break
		done
		;;
	*/csh | */tcsh)
		profile="$HOME/.cshrc"
		if [ "${SHELL##*/}" = tcsh ] && [ -f "$HOME/.tcshrc" ]; then
			profile="$HOME/.tcshrc"
		fi
		line="setenv PATH \"\${PATH}:\$HOME/$1\""
		;;
	*/fish)
		profile="${XDG_CONFIG_HOME:-$HOME/.config}/fish/config.fish"
		mkdir -p "${profile%/*}"
		line="fish_add_path --append \"\$HOME/$1\""
		;;
	*) profile="$HOME/.profile" ;;
	esac
	if ! grep -qxF "$line" "$profile" 2>/dev/null; then
		printf '\n%s\n' "$line" >>"$profile"
		echo "added $HOME/$1 to PATH in $profile"
	fi
	echo "To use Linkz in this terminal, run: $line"
}

copy_linkz() {
	source_linkz="$here/../../Linkz"
	if [ ! -f "$source_linkz" ] || [ -L "$source_linkz" ]; then
		echo "error: run this script from the unpacked release or supply the path to an installed Linkz" >&2
		exit 1
	fi
	if [ -L "$linkz" ] || [ -d "$linkz" ]; then
		echo "error: refusing to replace a link or directory at $linkz" >&2
		exit 1
	fi
	bindir=${linkz%/*}
	mkdir -p "$bindir"
	# Stage beside the target so a failed copy leaves the running version intact.
	tmp=$(mktemp "$bindir/.Linkz.XXXXXX")
	trap 'rm -f "$tmp"' EXIT
	cp "$source_linkz" "$tmp"
	chmod 755 "$tmp"
	if [ "$platform" = macosx ]; then
		attrs=$(xattr "$tmp")
		if printf '%s\n' "$attrs" | grep -qxF com.apple.quarantine; then
			xattr -d com.apple.quarantine "$tmp"
		fi
	fi
	mv -f "$tmp" "$linkz"
	trap - EXIT
	echo "installed $linkz"
	add_to_path "$subdir"
}

subdir=
if [ "$#" -gt 0 ]; then
	linkz=$1
else
	case $here in
	*/Caskroom/linkz/*/install/*) linkz="${here%%/Caskroom/*}/bin/Linkz" ;;
	*)
		subdir=bin
		case "$platform" in
		linux) subdir=.local/bin ;;
		macosx)
			case ":$PATH:" in
			*":$HOME/bin:"*) ;;
			*":$HOME/.local/bin:"*) subdir=.local/bin ;;
			esac
			;;
		esac
		linkz="$HOME/$subdir/Linkz"
		;;
	esac
fi
case $linkz in
/*) ;;
*) linkz="$PWD/$linkz" ;;
esac
# A versioned Caskroom path disappears on upgrade.
case $linkz in
*/Caskroom/linkz/*/Linkz) linkz="${linkz%%/Caskroom/*}/bin/Linkz" ;;
esac
# These paths go into quoted commands in a plist, systemd unit or crontab.
case $linkz in
*[\"\\\$\`\&\<\>\|%]* | *'
'*)
	echo "error: unsupported character in $linkz" >&2
	exit 1
	;;
esac

if [ -n "$subdir" ]; then
	copy_linkz
elif [ ! -f "$linkz" ] || [ ! -x "$linkz" ]; then
	echo "error: $linkz is missing or not executable" >&2
	exit 1
fi

if [ ! -f "$config" ]; then
	echo "Create your config file with:" >&2
	echo "mkdir -p \"$HOME/.config/linkz\"" >&2
	echo "\"$linkz\" -exampleConfig > \"$config\"" >&2
	echo "Set linkz_file in $config, then rerun the installer." >&2
fi
