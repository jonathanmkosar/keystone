#!/bin/bash
# Registers the Keystone watchdog, a launchd agent for the signed-in person:
# at sign-in, and every two minutes after, it runs start-keystone.sh --watch,
# which starts Keystone only when nothing listens on the address and no
# release holds it. It runs only while that person is signed in, so it needs
# no password and no sudo. docs/runbooks/start-on-macos.md.
#
#   tools/macos/install-watchdog.sh --address 127.0.0.1:9080
#   tools/macos/install-watchdog.sh --remove
#
# The agent's file is written to ~/Library/LaunchAgents, outside the
# checkout: it holds this install's address and this checkout's folder.

address='127.0.0.1:7900'
every=2
remove=0
while [ "$#" -gt 0 ]; do
    case "$1" in
        --address) address="${2:?--address needs a host and a port}"; shift 2 ;;
        --every-minutes) every="${2:?--every-minutes needs a number}"; shift 2 ;;
        --remove) remove=1; shift ;;
        *) echo "usage: install-watchdog.sh [--address host:port] [--every-minutes n] | --remove" >&2; exit 2 ;;
    esac
done

set -u
label='local.keystone.watchdog'
agents="$HOME/Library/LaunchAgents"
plist="$agents/$label.plist"
domain="gui/$(id -u)"

if [ "$remove" = 1 ]; then
    launchctl bootout "$domain/$label" 2>/dev/null
    rm -f "$plist"
    echo "Removed the agent '$label'. A Keystone that is running was left running."
    exit 0
fi

case "$every" in
    ''|*[!0-9]*|0) echo "--every-minutes takes a whole number of minutes, 1 or more." >&2; exit 2 ;;
esac
case "${address##*:}" in
    ''|*[!0-9]*) echo "The address $address has no port." >&2; exit 2 ;;
esac

here=$(cd "$(dirname "$0")" && pwd -P)
repo=$(cd "$here/../.." && pwd -P)
logs="$HOME/Library/Logs/Keystone"
mkdir -p "$agents" "$logs" || exit 1

# Text as a property list holds it.
xml() {
    printf '%s' "$1" | sed -e 's/&/\&amp;/g' -e 's/</\&lt;/g' -e 's/>/\&gt;/g'
}

# RunAtLoad starts it at sign-in and StartInterval every few minutes after.
# AbandonProcessGroup leaves the server running when the script that started
# it ends; without it launchd ends everything the script started.
cat > "$plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>$label</string>
    <key>ProgramArguments</key>
    <array>
        <string>/bin/bash</string>
        <string>$(xml "$here/start-keystone.sh")</string>
        <string>--address</string>
        <string>$(xml "$address")</string>
        <string>--watch</string>
    </array>
    <key>WorkingDirectory</key>
    <string>$(xml "$repo")</string>
    <key>RunAtLoad</key>
    <true/>
    <key>StartInterval</key>
    <integer>$((every * 60))</integer>
    <key>AbandonProcessGroup</key>
    <true/>
    <key>StandardOutPath</key>
    <string>$(xml "$logs/watchdog.log")</string>
    <key>StandardErrorPath</key>
    <string>$(xml "$logs/watchdog.log")</string>
</dict>
</plist>
EOF
if ! plutil -lint "$plist" > /dev/null; then
    echo "The agent's file $plist does not read as a property list." >&2
    exit 1
fi

# An agent of the same name is taken out first, and launchd is given a
# moment to let it go: it refuses a second one of the same name.
if launchctl bootout "$domain/$label" 2>/dev/null; then
    for _ in 1 2 3 4 5 6 7 8 9 10; do
        launchctl print "$domain/$label" > /dev/null 2>&1 || break
        sleep 0.5
    done
fi
if ! launchctl bootstrap "$domain" "$plist"; then
    echo "launchd did not take the agent. It is loaded for the person signed in at the screen: run this in a Terminal window on the Mac itself." >&2
    exit 1
fi
echo "Registered '$label': at sign-in and every $every minutes, for $address."
