#!/bin/sh
# Measures what a running Linkz costs: memory, and CPU while idle and in use.
# Prints a Markdown table; BENCHMARK.md explains the results.
#
# Usage: bench/resources.sh [path to Linkz]   (default: bin/Linkz)
# IDLE sets the idle time in seconds per file size (default 25, so the
# whole run takes about 2 minutes).
# PORT sets the port Linkz listens on (default 18888).
# Needs curl and awk. Uses a temporary config and linkz files only.
set -eu

linkz=${1:-bin/Linkz}
idle=${IDLE:-25}
port=${PORT:-18888}
url=http://localhost:$port
dir=$(mktemp -d)
pid=
events=
cleanup() {
	[ -n "$events" ] && kill "$events" 2>/dev/null
	[ -n "$pid" ] && kill "$pid" 2>/dev/null
	rm -rf "$dir"
}
trap cleanup EXIT
: >"$dir/config.toml"

# cpu_ms prints the user and system CPU time of process $1 in milliseconds.
cpu_ms() {
	if [ -r "/proc/$1/stat" ]; then
		awk -v hz="$(getconf CLK_TCK)" '{print int(($14 + $15) * 1000 / hz)}' "/proc/$1/stat"
	else # macOS and BSD: [[hh:]mm:]ss.cc
		ps -o time= -p "$1" | awk '{n = split($1, a, ":"); s = a[n]
			if (n > 1) s += a[n-1] * 60; if (n > 2) s += a[n-2] * 3600
			print int(s * 1000)}'
	fi
}

# rss_mib prints the resident memory of process $1 in MiB.
rss_mib() {
	if [ -r "/proc/$1/status" ]; then
		awk '/^VmRSS/ {printf "%.0f", $2 / 1024}' "/proc/$1/status"
	else
		ps -o rss= -p "$1" | awk '{printf "%.0f", $1 / 1024}'
	fi
}

# gen writes a linkz file with $1 bookmarks in folders of 100.
gen() {
	awk -v n="$1" 'BEGIN {
		printf "{\"bookmarks\":["
		for (f = 0; f * 100 < n; f++) {
			printf "%s{\"title\":\"Folder %d\",\"children\":[", (f ? "," : ""), f
			for (i = f * 100; i < n && i < (f + 1) * 100; i++)
				printf "%s{\"title\":\"Bookmark %d\",\"url\":\"https://example.com/page/%d\",\"notes\":\"Some notes for bookmark %d\",\"tags\":[\"tag%d\",\"common\"]}", (i > f * 100 ? "," : ""), i, i, i, i % 50
			printf "]}"
		}
		print "]}"
	}'
}

# machine prints the CPU, number of cores and memory of this computer.
machine() {
	if [ -r /proc/meminfo ]; then
		cpu=$(awk -F': ' '/^model name/ {print $2; exit}' /proc/cpuinfo)
		mem=$(awk '/^MemTotal/ {printf "%.0f", $2 / 1048576}' /proc/meminfo)
	else
		cpu=$(sysctl -n machdep.cpu.brand_string)
		mem=$(sysctl -n hw.memsize | awk '{printf "%.0f", $1 / 1073741824}')
	fi
	echo "${cpu:-$(uname -m)} ($(getconf _NPROCESSORS_ONLN) cores, $mem GiB) with $(uname -s)"
}

echo "Measured on $(date +%Y-%m-%d) on $(machine): Linkz" \
	"from commit \`$(git rev-parse --short HEAD 2>/dev/null || echo unknown)\`," \
	"$(go version "$linkz" 2>/dev/null | awk '{print $2}'), $idle s idle per file size."
echo
echo "| Bookmarks | File | Memory after start | CPU while idle | Memory after use | CPU for 100 loads + 20 saves |"
echo "|---:|---:|---:|---:|---:|---:|"

for n in example 1000 10000 50000; do
	file=$dir/linkz-$n.json
	if [ "$n" = example ]; then "$linkz" -exampleLinkz >"$file"; else gen "$n" >"$file"; fi

	"$linkz" -config "$dir/config.toml" -port "$port" "$file" >"$dir/log" 2>&1 &
	pid=$!
	until curl -sf -o /dev/null "$url/data"; do
		kill -0 "$pid" 2>/dev/null || { cat "$dir/log" >&2; exit 1; }
		sleep 0.1
	done
	sleep 2
	# After the start: Linkz adds an id to each bookmark on first load.
	size=$(wc -c <"$file" | awk '{printf "%.0f KiB", $1 / 1024}')
	start_rss=$(rss_mib "$pid")

	# Idle as with the new tab page open: one browser holds the event stream.
	curl -sN -o /dev/null "$url/events" &
	events=$!
	c0=$(cpu_ms "$pid")
	sleep "$idle"
	c1=$(cpu_ms "$pid")
	idle_cpu=$(awk -v ms=$((c1 - c0)) -v s="$idle" 'BEGIN {printf "%.1f ms/min (%.4f %%)", ms * 60 / s, ms / s / 10}')

	c0=$(cpu_ms "$pid")
	i=0
	while [ $i -lt 100 ]; do curl -sf -o /dev/null "$url/data"; i=$((i + 1)); done
	i=0
	while [ $i -lt 20 ]; do
		curl -sf -o /dev/null -H 'Content-Type: application/json' \
			-d "{\"title\":\"New $i\",\"url\":\"https://example.org/$i\"}" "$url/bookmarks"
		i=$((i + 1))
	done
	c1=$(cpu_ms "$pid")
	use_rss=$(rss_mib "$pid")

	echo "| $n | $size | $start_rss MiB | $idle_cpu | $use_rss MiB | $((c1 - c0)) ms |"
	kill "$events" "$pid"
	wait "$events" "$pid" 2>/dev/null || true
	events='' pid=''
done
