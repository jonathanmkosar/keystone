#!/bin/bash
# Starts Keystone in the background unless something is already listening on
# the address. macOS runs it at sign-in, and every two minutes after, through
# the launchd agent install-watchdog.sh makes, so a server that stops is
# started again: docs/runbooks/start-on-macos.md.
#
#   tools/macos/start-keystone.sh --address 127.0.0.1:9080
#
# The server runs from this checkout's live build, with this checkout as its
# folder, so its data folder is the checkout's data/. The live build is the
# slot bin/live.txt names, bin/a/keystone or bin/b/keystone, as
# release-keystone.sh leaves it, or bin/keystone in a checkout that has never
# been released (slots.sh). Its output goes to ~/Library/Logs/Keystone,
# keeping the newest ten runs.
#
# --watch is how the watchdog calls it: it starts nothing while the hold file
# bin/keystone.hold exists (a release or a restore is under way,
# release-keystone.sh makes it), builds nothing, and writes each start it
# makes to restarts.log, so a server that stopped on its own is on record.

address='127.0.0.1:7900'
watch=0
while [ "$#" -gt 0 ]; do
    case "$1" in
        --address) address="${2:?--address needs a host and a port}"; shift 2 ;;
        --watch) watch=1; shift ;;
        *) echo "usage: start-keystone.sh [--address host:port] [--watch]" >&2; exit 2 ;;
    esac
done

set -u
here=$(cd "$(dirname "$0")" && pwd -P)
repo=$(cd "$here/../.." && pwd -P)
. "$here/slots.sh"
exe=$(keystone_exe "$repo") || exit 1
slot=$(keystone_live_slot "$repo") || exit 1
hold="$repo/bin/keystone.hold"
logs="$HOME/Library/Logs/Keystone"
mkdir -p "$logs" || exit 1

port="${address##*:}"
wanted="${address%:*}"
case "$port" in
    ''|*[!0-9]*) echo "The address $address has no port." >&2; exit 2 ;;
esac

note() {
    printf '%s %s\n' "$(date '+%Y-%m-%dT%H:%M:%S')" "$1" >> "$logs/restarts.log"
}

# Whether a listener's address takes what is sent to the wanted one.
covers() {
    [ "$1" = "$wanted" ] || [ "$1" = '*' ] ||
        { [ "$wanted" = localhost ] && { [ "$1" = 127.0.0.1 ] || [ "$1" = '[::1]' ]; }; }
}

listening=$(keystone_listeners "$port")
if [ -n "$listening" ]; then
    while read -r pid at; do
        # Already running on this address, or the port is taken there: start nothing.
        covers "$at" && exit 0
    done <<EOF
$listening
EOF
    # Something listens on this port on another address only, as a Keystone
    # started by hand on the home network's address did on the Windows
    # install on December 5, 2026: the tunnel could not reach it, and a check
    # of the port alone took it for running. A Keystone of this checkout is
    # stopped and started again on the right address; anything else is left.
    if [ "$watch" = 1 ] && [ -e "$hold" ]; then exit 0; fi
    ours=''
    while read -r pid at; do
        if keystone_is_ours "$repo" "$pid"; then ours="$ours $pid"; fi
    done <<EOF
$listening
EOF
    [ -n "$ours" ] || exit 0
    # shellcheck disable=SC2086
    keystone_stop_pids $ours
    if [ "$watch" = 1 ]; then
        note "keystone listened on port $port but not on $wanted; stopped it"
    fi
fi

if [ "$watch" = 1 ]; then
    [ -e "$hold" ] && exit 0 # stopped on purpose
    [ -x "$exe" ] || exit 0  # a build is someone else's to make
fi

if [ ! -x "$exe" ]; then
    if [ -n "$slot" ]; then
        echo "bin/live.txt names slot $slot, and $exe is not there. Run release-keystone.sh." >&2
        exit 1
    fi
    (cd "$repo" && go build -o bin/keystone ./cmd/keystone)
    if [ ! -x "$exe" ]; then
        echo "Keystone could not be built at $exe" >&2
        exit 1
    fi
fi

stamp=$(date '+%Y%m%d-%H%M%S')
# The server takes nothing from this script but its folder: its input is
# closed and its output goes to the logs, so a caller that reads this
# script's output does not wait for as long as the server runs. nohup keeps
# it running when the window that started it is closed, and the launchd
# agent leaves it be when this script ends (AbandonProcessGroup).
cd "$repo" || exit 1
nohup "$exe" serve --address "$address" \
    > "$logs/keystone-$stamp.log" 2> "$logs/keystone-$stamp.err.log" < /dev/null &

if [ "$watch" = 1 ]; then
    note "nothing listened on $address; started keystone-$stamp"
fi

# Keep the newest ten runs' logs.
ls -1t "$logs" | grep -E '^keystone-[0-9]{8}-[0-9]{6}\.log$' | tail -n +11 | while read -r old; do
    rm -f "$logs/$old" "$logs/${old%.log}.err.log"
done
exit 0
