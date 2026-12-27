#!/bin/bash
# Releases a new build of Keystone beside the one that is live, and switches
# to it: docs/runbooks/start-on-macos.md, decision 1004.
#
#   tools/macos/release-keystone.sh --address 127.0.0.1:9080
#
# Two builds are kept, bin/a/keystone and bin/b/keystone, and bin/live.txt
# names the live one (slots.sh). A release:
#
#   1. builds into bin/next/ while the live server keeps serving;
#   2. smoke-tests that build on a free port with a data folder of its own
#      that holds only the test tenant (go run ./tools/smoke -candidate), so
#      it never opens the live data; a build that fails goes no further and
#      the live server is not touched;
#   3. moves it into the slot that is not live, in place of the build before
#      last;
#   4. holds the watchdog, stops the live server, copies the databases first
#      when the new build carries a migration the live one does not, names
#      the new slot in bin/live.txt, starts it and lets the hold go: the
#      server is down for the stop and the start, a few seconds;
#   5. smoke-tests the live server (go run ./tools/smoke -address). If that
#      fails and no migration was carried, the build before is started again.
#
# Only one build is ever running on the data folder. The full checks follow:
# go run ./tools/verify.
#
# --switch-back stops the live build and starts the other slot's, the build
# that was live before. When the live build went live over a migration, the
# earlier build would refuse the databases, so --restore <folder> must name
# the copy the release made; what was written since that release is lost.
#
# --stop-only stops the server and leaves the hold in place, for a restore;
# run start-keystone.sh afterwards and delete bin/keystone.hold.
#
# --waymarks <folder> names a checkout of Waymarks. Its program is built into
# the same slot as Keystone's, where Keystone finds it when the admin turns
# Waymarks for everyone on (P12-06). A later release without it takes the
# live slot's program along, so it is given again only to update Waymarks.
#
# Only a Keystone of this checkout is ever stopped. When something else
# listens on the port, the release says so and stops nothing.

address='127.0.0.1:7900'
stop_only=0
switch_back=0
restore=''
data=''
keep_copies=3
waymarks=''
usage='usage: release-keystone.sh [--address host:port] [--waymarks checkout] [--stop-only | --switch-back [--restore folder]] [--data folder] [--keep-copies n]'
while [ "$#" -gt 0 ]; do
    case "$1" in
        --address) address="${2:?--address needs a host and a port}"; shift 2 ;;
        --stop-only) stop_only=1; shift ;;
        --switch-back) switch_back=1; shift ;;
        --restore) restore="${2:?--restore needs a folder}"; shift 2 ;;
        --data) data="${2:?--data needs a folder}"; shift 2 ;;
        --waymarks) waymarks="${2:?--waymarks needs a folder}"; shift 2 ;;
        --keep-copies) keep_copies="${2:?--keep-copies needs a number}"; shift 2 ;;
        *) echo "$usage" >&2; exit 2 ;;
    esac
done

set -u
here=$(cd "$(dirname "$0")" && pwd -P)
repo=$(cd "$here/../.." && pwd -P)
. "$here/slots.sh"
bin="$repo/bin"
hold="$bin/keystone.hold"
live_file="$bin/live.txt"
[ -n "$data" ] || data="$repo/data"
port="${address##*:}"
logs="$HOME/Library/Logs/Keystone"

die() {
    echo "$1" >&2
    exit 1
}

# The watchdog keeps Keystone on the address it was installed with. A
# release on the same port and another host (127.0.0.1 where the watchdog
# has 0.0.0.0) would be stopped and started again by the watchdog a minute
# later, cutting every open connection a second time. So the release takes
# the watchdog's address when the ports agree.
watchdog_plist="$HOME/Library/LaunchAgents/local.keystone.watchdog.plist"
if [ -f "$watchdog_plist" ]; then
    watched=$(plutil -extract ProgramArguments json -o - "$watchdog_plist" 2>/dev/null |
        tr ',' '\n' | tr -d '[]"' | sed 's#\\/#/#g' | grep -A1 -x -- '--address' | tail -1)
    if [ -n "$watched" ] && [ "${watched##*:}" = "$port" ] && [ "$watched" != "$address" ]; then
        echo "The watchdog keeps Keystone on $watched, so the release uses that address, not $address."
        address="$watched"
    fi
fi
again="tools/macos/release-keystone.sh --address $address"
# The smoke test asks only this machine's own address: a server listening on
# every address (0.0.0.0) is asked at 127.0.0.1.
ask="$address"
case "$address" in 0.0.0.0:*) ask="127.0.0.1:$port" ;; esac

case "$port" in
    ''|*[!0-9]*) die "The address $address has no port." ;;
esac
case "$keep_copies" in
    ''|*[!0-9]*) die "--keep-copies takes a whole number." ;;
esac
mkdir -p "$bin" || exit 1

if [ -e "$hold" ]; then
    die "A release or a restore is under way: $hold is there. If none is, delete it and run this again."
fi

set_hold() {
    echo "held by release-keystone.sh at $(date '+%Y-%m-%dT%H:%M:%S')" > "$hold"
}

# Stops the Keystone of this checkout that listens on the port. Anything
# else that listens there is not this script's to stop: it fails and names it.
stop_server() {
    local listening pid at ours='' other=''
    listening=$(keystone_listeners "$port")
    [ -n "$listening" ] || return 0
    while read -r pid at; do
        if keystone_is_ours "$repo" "$pid"; then
            ours="$ours $pid"
        else
            other="$other $pid ($(keystone_program "$pid"))"
        fi
    done <<EOF
$listening
EOF
    if [ -n "$other" ]; then
        echo "Port $port is held by a program that is not this checkout's Keystone:$other. Nothing was stopped." >&2
        return 1
    fi
    # shellcheck disable=SC2086
    keystone_stop_pids $ours || { echo "Keystone on port $port did not stop." >&2; return 1; }
    return 0
}

start_server() {
    "$here/start-keystone.sh" --address "$address"
}

# The migrations a slot's build carries, as the release that built it wrote
# them down. Fails when it did not.
slot_migrations() {
    [ -n "$1" ] && [ -f "$bin/$1/migrations.txt" ] || return 1
    grep -v '^[[:space:]]*$' "$bin/$1/migrations.txt"
    return 0
}

# The migrations this checkout's source carries, tenant and admin.
source_migrations() {
    local part dir f
    for part in tenant adminaccount; do
        dir="$repo/internal/$part/migrations"
        [ -d "$dir" ] || continue
        for f in "$dir"/*.sql; do
            [ -f "$f" ] && echo "$part/$(basename "$f")"
        done
    done
}

# The files a migration can change, as paths under the folder given: every
# database with what SQLite keeps beside it, keystone.json, and each person's
# seal. Not the copies' own folder.
database_files() {
    (cd "$1" && find . -type f \( -name '*.db' -o -name '*.db-*' -o -name keystone.json -o -name seal.json \) \
        -not -path './backups/*' | sed 's|^\./||')
}

# Copies the databases, with the server stopped, to
# data/backups/before-release/<time>/ and keeps the newest $keep_copies.
# Prints the copy's folder, or nothing when there was nothing to copy.
save_databases() {
    local all to rel old
    [ -d "$data" ] || return 0
    all="$data/backups/before-release"
    to="$all/$(date '+%Y%m%d-%H%M%S')"
    database_files "$data" | while IFS= read -r rel; do
        mkdir -p "$to/$(dirname "$rel")" && cp -p "$data/$rel" "$to/$rel" || exit 1
    done || return 1
    [ -d "$to" ] || return 0
    ls -1 "$all" | sort -r | tail -n +$((keep_copies + 1)) | while IFS= read -r old; do
        rm -rf "${all:?}/$old"
    done
    printf '%s\n' "$to"
}

# Puts a copy back, with the server stopped. What SQLite kept beside a
# database since the copy is removed first: a newer journal beside an older
# database would be applied to it.
restore_databases() {
    local from rel side
    from=$(cd "$1" && pwd -P) || return 1
    (cd "$from" && find . -type f | sed 's|^\./||') | while IFS= read -r rel; do
        case "$rel" in
            *.db) for side in -journal -wal -shm; do rm -f "$data/$rel$side"; done ;;
        esac
    done
    (cd "$from" && find . -type f | sed 's|^\./||') | while IFS= read -r rel; do
        mkdir -p "$data/$(dirname "$rel")" && cp -p "$from/$rel" "$data/$rel" || exit 1
    done
}

# Runs go from the checkout's folder and says whether it ended well.
run_go() {
    (cd "$repo" && go "$@")
}

# Stops the live build and starts the slot named, under the hold. The second
# argument, when given, is a function run between the stop and the start.
# Whatever fails, a server is started: the new slot's once bin/live.txt
# names it, the old one's until then.
switch_slot() {
    local to="$1" before="${2:-}" ok=1
    set_hold
    stop_server || ok=0
    if [ "$ok" = 1 ] && [ -n "$before" ]; then "$before" || ok=0; fi
    if [ "$ok" = 1 ]; then printf '%s\n' "$to" > "$live_file" || ok=0; fi
    start_server || ok=0
    rm -f "$hold"
    [ "$ok" = 1 ]
}

if [ "$stop_only" = 1 ]; then
    set_hold
    if ! stop_server; then
        rm -f "$hold"
        exit 1
    fi
    echo "Stopped Keystone on $address. The watchdog is held until $hold is deleted."
    exit 0
fi

live=$(keystone_live_slot "$repo") || exit 1

if [ "$switch_back" = 1 ]; then
    [ -n "$live" ] || die 'No release with two slots has been made here, so there is no build to switch back to.'
    other=$(keystone_other_slot "$live")
    [ -x "$bin/$other/keystone" ] || die "Slot $other holds no build to switch back to."
    note="$bin/$live/copy.txt"
    if [ -f "$note" ] && [ -z "$restore" ]; then
        copy=$(head -n 1 "$note")
        die "The live build went live over a migration, and the build in slot $other would refuse the databases as they are now. The databases as they were before that release are in $copy. To go back to them, losing what was written since: $again --switch-back --restore \"$copy\""
    fi
    if [ -n "$restore" ] && [ ! -d "$restore" ]; then die "$restore is not there."; fi
    put_back() { restore_databases "$restore"; }
    if [ -n "$restore" ]; then
        switch_slot "$other" put_back || die "The switch back to slot $other failed. Look at what is running on $address."
    else
        switch_slot "$other" || die "The switch back to slot $other failed. Look at what is running on $address."
    fi
    # The earlier build's page is its own, not this checkout's.
    if ! run_go run ./tools/smoke -address "$ask" -any-page; then
        die "Switched back to slot $other, and the server failed its smoke test. Slot $live is still on disk: $again --switch-back"
    fi
    if [ -n "$restore" ]; then
        echo "Switched back: slot $other is live on $address, on the databases from $restore."
    else
        echo "Switched back: slot $other is live on $address."
    fi
    exit 0
fi

# The first release with two slots: the build that is running becomes slot
# b, so there is a build to switch back to.
legacy="$bin/keystone"
first=0
if [ -z "$live" ] && [ -x "$legacy" ]; then
    first=1
    mkdir -p "$bin/b" && cp -p "$legacy" "$bin/b/keystone" || exit 1
    live=b
fi
idle=$(keystone_other_slot "$live")

# 1. Build beside the live server.
next="$bin/next"
rm -rf "$next"
mkdir -p "$next" || exit 1
run_go build -o "$next/keystone" ./cmd/keystone || die 'The build failed. The live server was not touched.'
source_migrations > "$next/migrations.txt"
if [ -n "$waymarks" ]; then
    [ -d "$waymarks/cmd/waymarks" ] || die "$waymarks is not a checkout of Waymarks. The live server was not touched."
    (cd "$waymarks" && go build -o "$next/waymarks" ./cmd/waymarks) ||
        die 'The build of Waymarks failed. The live server was not touched.'
    for f in "$waymarks"/internal/store/migrations/*.sql; do
        [ -f "$f" ] && basename "$f"
    done > "$next/waymarks-migrations.txt"
elif [ -n "$live" ] && [ -x "$bin/$live/waymarks" ]; then
    cp -p "$bin/$live/waymarks" "$bin/$live/waymarks-migrations.txt" "$next/" ||
        die 'The Waymarks program of the live build could not be taken along. The live server was not touched.'
fi
commit=$(cd "$repo" && git rev-parse --short HEAD)
if [ -n "$(cd "$repo" && git status --porcelain)" ]; then commit="$commit with changes not committed"; fi
printf '%s\n' "$commit" > "$next/commit.txt"

# 2. Smoke-test it on test data, never the live data.
run_go run ./tools/smoke -candidate "$next/keystone" ||
    die 'The new build failed its smoke test on test data. The live server was not touched.'

# 3. It takes the place of the build before last.
new_count=0
listed=0
migrates=0
if had=$(slot_migrations "$live"); then
    listed=1
    new_count=$(grep -vxF -f <(printf '%s\n' "$had") "$next/migrations.txt" | grep -c .)
    [ "$new_count" -gt 0 ] && migrates=1
elif [ -n "$live" ]; then
    migrates=1
fi
# A newer Waymarks changes the databases of the ones Keystone runs, which are
# in the data folder and are copied with the rest.
if [ -n "$live" ] && [ -f "$bin/$live/waymarks-migrations.txt" ] && [ -f "$next/waymarks-migrations.txt" ]; then
    more=$(grep -vxF -f "$bin/$live/waymarks-migrations.txt" "$next/waymarks-migrations.txt" | grep -c .)
    if [ "$more" -gt 0 ]; then migrates=1; new_count=$((new_count + more)); fi
fi
slot_dir="$bin/$idle"
rm -rf "$slot_dir"
mv "$next" "$slot_dir" || exit 1

# 4. Switch.
copy=''
copy_first() {
    [ "$migrates" = 1 ] || return 0
    copy=$(save_databases)
}
if ! switch_slot "$idle" copy_first; then
    die "The switch to slot $idle failed. The slot bin/live.txt names was started: look at what is running on $address."
fi
[ -n "$copy" ] && printf '%s\n' "$copy" > "$slot_dir/copy.txt"
[ "$first" = 1 ] && rm -f "$legacy"

# 5. Smoke-test the live server.
if ! run_go run ./tools/smoke -address "$ask"; then
    [ -n "$live" ] || die 'The live server failed its smoke test on the new build, and there is no build before it to start.'
    if [ -n "$copy" ]; then
        die "The live server failed its smoke test on the new build, which carries a migration, so it was left running. To go back to the build and the databases before it: $again --switch-back --restore \"$copy\""
    fi
    switch_slot "$live"
    if run_go run ./tools/smoke -address "$ask" -any-page; then
        die "The live server failed its smoke test on the new build, so the build before it, slot $live, was started again, and it answers."
    fi
    die "The live server failed its smoke test on the new build. The build before it, slot $live, was started again and does not answer either: look at the newest logs in $logs."
fi

echo "Released: slot $idle is live on $address, built from $commit."
if [ -n "$copy" ]; then
    if [ "$listed" = 0 ]; then
        echo "The build before it left no list of its migrations, so the databases were copied first, to $copy."
    else
        echo "It carries $new_count new migration(s), so the databases were copied first, to $copy."
    fi
    echo "To switch back: $again --switch-back --restore \"$copy\""
elif [ -n "$live" ]; then
    echo "The build before it is in slot $live. To switch back: $again --switch-back"
fi
echo 'Now the full checks: go run ./tools/verify'
