# Which build is live, and what listens on a port. Read by start-keystone.sh
# and release-keystone.sh (sourced), so the two agree:
# docs/runbooks/start-on-macos.md.
#
# A release keeps two builds, bin/a/keystone and bin/b/keystone, and
# bin/live.txt names the one that serves: a or b. The other is the build that
# was live before, kept to switch back to. Only the live one is ever started
# on the data folder. A checkout that has never been released has no
# bin/live.txt, and its server is bin/keystone, as rebuild makes it.

# keystone_live_slot <repo>: prints a, b or nothing. Fails when bin/live.txt
# names anything else.
keystone_live_slot() {
    local file="$1/bin/live.txt" slot
    [ -f "$file" ] || return 0
    slot=$(head -n 1 "$file" | tr -d '[:space:]')
    if [ "$slot" != a ] && [ "$slot" != b ]; then
        echo "bin/live.txt names '$slot', and the slots are a and b." >&2
        return 1
    fi
    printf '%s\n' "$slot"
}

keystone_other_slot() {
    if [ "$1" = a ]; then echo b; else echo a; fi
}

# keystone_exe <repo>: the live build's path.
keystone_exe() {
    local slot
    slot=$(keystone_live_slot "$1") || return 1
    if [ -n "$slot" ]; then
        printf '%s\n' "$1/bin/$slot/keystone"
    else
        printf '%s\n' "$1/bin/keystone"
    fi
}

# keystone_listeners <port>: one line for each process that listens on the
# port, "<pid> <address>", the address as lsof writes it: 127.0.0.1, [::1], or
# * for every address.
keystone_listeners() {
    /usr/sbin/lsof -nP -iTCP:"$1" -sTCP:LISTEN -Fpn 2>/dev/null | awk '
        /^p/ { pid = substr($0, 2) }
        /^n/ { name = substr($0, 2); sub(/:[0-9]+$/, "", name); print pid, name }'
}

# keystone_program <pid>: the full path of the program the process runs.
# lsof reads it from the system; ps would give the path as it was typed,
# which for a server started by hand as bin/keystone names no folder.
keystone_program() {
    /usr/sbin/lsof -a -p "$1" -d txt -Fn 2>/dev/null | sed -n 's/^n//p' | head -n 1
}

# keystone_is_ours <repo> <pid>: whether the process is a build of this
# checkout, one in its bin folder.
keystone_is_ours() {
    case "$(keystone_program "$2")" in
        "$1"/bin/*) return 0 ;;
    esac
    return 1
}

# keystone_port_is_free <port>
keystone_port_is_free() {
    [ -z "$(keystone_listeners "$1")" ]
}

# keystone_any_alive <pid>...: whether any of the processes is still there.
keystone_any_alive() {
    local pid
    for pid in "$@"; do
        kill -0 "$pid" 2>/dev/null && return 0
    done
    return 1
}

# keystone_stop_pids <pid>...: asks each process to stop as Ctrl+C does, so
# the server closes its connections first, and ends what is still there after
# ten seconds. The port and the binary are free once it returns.
keystone_stop_pids() {
    local i
    [ "$#" -gt 0 ] || return 0
    kill -INT "$@" 2>/dev/null
    for i in $(seq 1 40); do
        keystone_any_alive "$@" || return 0
        sleep 0.25
    done
    kill -KILL "$@" 2>/dev/null
    for i in $(seq 1 20); do
        keystone_any_alive "$@" || return 0
        sleep 0.25
    done
    return 1
}
