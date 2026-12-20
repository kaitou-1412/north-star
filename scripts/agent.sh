#!/bin/sh
# Runs `north-star serve` as a macOS LaunchAgent: it starts at login and
# launchd restarts it if it crashes, so the browser never finds it missing.
#
#   scripts/agent.sh install   write the plist and (re)load it   (make agent)
#   scripts/agent.sh remove    unload it and delete the plist     (make agent-remove)
#   scripts/agent.sh print     print the plist without installing
set -eu

label=com.github.kaitou-1412.north-star
repo=$(cd "$(dirname "$0")/.." && pwd)
bin=$repo/bin/north-star
data=${NORTH_STAR_HOME:-$HOME/.north-star}
plist=$HOME/Library/LaunchAgents/$label.plist
domain=gui/$(id -u)

# launchd starts jobs with a bare PATH. Tell Claude runs `claude`, so put the
# folder it lives in first.
claude=$(command -v claude || true)
path=/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin
[ -n "$claude" ] && path=$(dirname "$claude"):$path

render() {
	home_env=""
	[ -n "${NORTH_STAR_HOME:-}" ] && home_env="
		<key>NORTH_STAR_HOME</key>
		<string>$NORTH_STAR_HOME</string>"
	cat <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>$label</string>
	<key>ProgramArguments</key>
	<array>
		<string>$bin</string>
		<string>serve</string>
	</array>
	<key>WorkingDirectory</key>
	<string>$repo</string>
	<key>EnvironmentVariables</key>
	<dict>
		<key>PATH</key>
		<string>$path</string>
		<key>LANG</key>
		<string>en_US.UTF-8</string>$home_env
	</dict>
	<!-- Start at login; restart after a crash, not after a clean stop. -->
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<dict>
		<key>SuccessfulExit</key>
		<false/>
	</dict>
	<key>ThrottleInterval</key>
	<integer>30</integer>
	<key>StandardOutPath</key>
	<string>$data/server.log</string>
	<key>StandardErrorPath</key>
	<string>$data/server.log</string>
</dict>
</plist>
EOF
}

loaded() { launchctl print "$domain/$label" >/dev/null 2>&1; }

unload() {
	loaded || return 0
	launchctl bootout "$domain/$label" 2>/dev/null || true
	i=0
	while loaded && [ $i -lt 20 ]; do sleep 0.25; i=$((i + 1)); done
}

case "${1:-}" in
print)
	render
	;;
install)
	[ -x "$bin" ] || { echo "build first: make build" >&2; exit 1; }
	[ -n "$claude" ] || echo "warning: claude isn't on your PATH, so Tell Claude will say it can't find it. Install Claude Code, then run make agent again." >&2
	unload
	if lsof -nP -iTCP:7474 -sTCP:LISTEN >/dev/null 2>&1; then
		echo "Something else is serving port 7474 (an earlier north-star serve?). Stop it, then run make agent again." >&2
		exit 1
	fi
	mkdir -p "$HOME/Library/LaunchAgents" && mkdir -p -m 700 "$data"
	render >"$plist"
	plutil -lint "$plist" >/dev/null
	launchctl bootstrap "$domain" "$plist"
	echo "Installed $plist. North Star starts at login; restart it with: make restart"
	;;
remove)
	unload
	rm -f "$plist"
	echo "Removed $label. Start North Star by hand with: ./bin/north-star serve"
	;;
*)
	echo "usage: $0 install|remove|print" >&2
	exit 2
	;;
esac
