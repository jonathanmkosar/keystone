#!/bin/bash
# Gives Keystone a Cloudflare tunnel of its own on this Mac: a named tunnel,
# a config file with one rule that sends one host name to Keystone's address,
# and a launchd agent that runs cloudflared for the signed-in person at
# sign-in and starts it again if it stops. It needs no password and no sudo.
# docs/runbooks/start-on-macos.md.
#
#   tools/macos/install-tunnel.sh --host example.com --address 127.0.0.1:9080
#   tools/macos/install-tunnel.sh --host example.com --address 127.0.0.1:9080 --route-dns
#   tools/macos/install-tunnel.sh --remove
#
# The first line makes the tunnel and runs it, and changes nothing anyone can
# see: the host name still goes where it went. --route-dns points the host
# name at this tunnel, which is the moment people reach this Mac. The same
# line with another tunnel's name points it back.
#
# --tunnel names the tunnel (keystone). A tunnel's credentials stay on the
# machine that made it, so a name already used on another machine is refused:
# pick another. --access-team and --access-aud, given together, make
# cloudflared itself refuse a request that has not passed that Cloudflare
# Access application, before Keystone sees it. --config-only writes and
# checks the file and starts nothing.
#
# The tunnel's file and credentials are written to ~/.cloudflared, and the
# agent's file to ~/Library/LaunchAgents, outside the checkout: they hold
# this install's host name and address. Another tunnel on the same Mac, with
# its own file and agent, is not touched.

host=''
address='127.0.0.1:7900'
tunnel='keystone'
team=''
aud=''
cloudflared=''
route=0
config_only=0
remove=0
usage='usage: install-tunnel.sh --host name [--address host:port] [--tunnel name] [--access-team team --access-aud tag] [--cloudflared path] [--config-only] [--route-dns] | --remove'
while [ "$#" -gt 0 ]; do
    case "$1" in
        --host) host="${2:?--host needs a host name}"; shift 2 ;;
        --address) address="${2:?--address needs a host and a port}"; shift 2 ;;
        --tunnel) tunnel="${2:?--tunnel needs a name}"; shift 2 ;;
        --access-team) team="${2:?--access-team needs the team name}"; shift 2 ;;
        --access-aud) aud="${2:?--access-aud needs the audience tag}"; shift 2 ;;
        --cloudflared) cloudflared="${2:?--cloudflared needs a path}"; shift 2 ;;
        --route-dns) route=1; shift ;;
        --config-only) config_only=1; shift ;;
        --remove) remove=1; shift ;;
        *) echo "$usage" >&2; exit 2 ;;
    esac
done

set -u
label='local.keystone.tunnel'
agents="$HOME/Library/LaunchAgents"
plist="$agents/$label.plist"
domain="gui/$(id -u)"
home_cf="$HOME/.cloudflared"
logs="$HOME/Library/Logs/Keystone"

if [ "$remove" = 1 ]; then
    launchctl bootout "$domain/$label" 2>/dev/null
    rm -f "$plist"
    echo "Removed the agent '$label', so this Mac no longer runs Keystone's tunnel."
    echo "The tunnel, its file and credentials in $home_cf, and the host name's DNS record were left as they are."
    exit 0
fi

# The values are checked before anything is made.
case "$host" in
    '') echo "$usage" >&2; exit 2 ;;
    *[!A-Za-z0-9.-]*|.*|*.|-*|*..*) echo "The host name $host does not read as one." >&2; exit 2 ;;
    *.*) ;;
    *) echo "The host name $host has no domain." >&2; exit 2 ;;
esac
case "${address##*:}" in
    ''|*[!0-9]*) echo "The address $address has no port." >&2; exit 2 ;;
esac
case "$address" in
    *[!A-Za-z0-9.:-]*|:*) echo "The address $address does not read as a host and a port." >&2; exit 2 ;;
esac
case "$tunnel" in
    *[!A-Za-z0-9_-]*|-*) echo "A tunnel's name is letters, digits, - and _." >&2; exit 2 ;;
esac
team="${team#https://}"
team="${team%%/*}"
team="${team%.cloudflareaccess.com}"
if [ -n "$team$aud" ]; then
    if [ -z "$team" ] || [ -z "$aud" ]; then
        echo "--access-team and --access-aud go together: the team name and the application's audience tag." >&2
        exit 2
    fi
    case "$team" in *[!A-Za-z0-9-]*) echo "The team name $team does not read as one." >&2; exit 2 ;; esac
    case "$aud" in *[!0-9a-f]*) echo "The audience tag is a run of digits and the letters a to f." >&2; exit 2 ;; esac
fi

if [ -z "$cloudflared" ]; then
    cloudflared=$(command -v cloudflared || true)
    [ -n "$cloudflared" ] || cloudflared="$home_cf/bin/cloudflared"
fi
if [ ! -x "$cloudflared" ]; then
    echo "cloudflared is not on this Mac. Install it (brew install cloudflared), or name it with --cloudflared." >&2
    exit 1
fi
if [ ! -f "$home_cf/cert.pem" ]; then
    echo "This Mac is not signed in to Cloudflare for tunnels. Run this once, and choose the host name's domain in the browser it opens:" >&2
    echo "    $cloudflared tunnel login" >&2
    exit 1
fi

# The tunnel: the one of this name whose credentials are here, or a new one.
list=$("$cloudflared" tunnel list --output json --name "$tunnel" 2>/dev/null)
if [ -z "$list" ]; then
    echo "Cloudflare did not answer with the list of tunnels. Nothing was changed." >&2
    exit 1
fi
id=$(printf '%s' "$list" | plutil -extract 0.id raw -o - - 2>/dev/null || true)
case "$id" in
    ''|*[!0-9a-f-]*)
        if [ "$config_only" = 1 ]; then
            echo "There is no tunnel named '$tunnel' yet, and --config-only makes none." >&2
            exit 1
        fi
        echo "Making the tunnel '$tunnel'."
        "$cloudflared" tunnel create "$tunnel" > /dev/null || { echo "Cloudflare did not make the tunnel." >&2; exit 1; }
        id=$("$cloudflared" tunnel list --output json --name "$tunnel" 2>/dev/null | plutil -extract 0.id raw -o - - 2>/dev/null || true)
        case "$id" in ''|*[!0-9a-f-]*) echo "The tunnel was made but its id could not be read. Run this again." >&2; exit 1 ;; esac
        ;;
esac
credentials="$home_cf/$id.json"
if [ ! -f "$credentials" ]; then
    echo "A tunnel named '$tunnel' exists, but its credentials are not on this Mac: another machine made it." >&2
    echo "Give this Mac a tunnel of its own with --tunnel and another name. Nothing was changed." >&2
    exit 1
fi

# The file: one rule for the host, and 404 for anything else.
config="$home_cf/$tunnel.yml"
new="$config.new"
{
    echo "tunnel: $id"
    echo "credentials-file: $credentials"
    echo "ingress:"
    echo "  - hostname: $host"
    echo "    service: http://$address"
    if [ -n "$team" ]; then
        echo "    originRequest:"
        echo "      access:"
        echo "        required: true"
        echo "        teamName: $team"
        echo "        audTag:"
        echo "          - $aud"
    fi
    echo "  - service: http_status:404"
} > "$new" || exit 1
if ! "$cloudflared" tunnel --config "$new" ingress validate > /dev/null 2>&1; then
    echo "cloudflared refused the rules in $new. Nothing else was changed." >&2
    exit 1
fi
if [ -f "$config" ] && ! cmp -s "$config" "$new"; then
    backup="$config.$(date +%Y%m%d-%H%M%S).backup"
    cp -p "$config" "$backup" || exit 1
    echo "The file was there with other contents. The old one is $backup."
fi
mv "$new" "$config" || exit 1
chmod 600 "$config"
echo "Wrote $config: $host goes to http://$address."
if [ -n "$team" ]; then
    echo "cloudflared lets through only what has passed the Cloudflare Access application of team '$team'."
fi
if [ "$config_only" = 1 ]; then
    echo "Nothing was started and no DNS record was changed."
    exit 0
fi

mkdir -p "$agents" "$logs" || exit 1

# Text as a property list holds it.
xml() {
    printf '%s' "$1" | sed -e 's/&/\&amp;/g' -e 's/</\&lt;/g' -e 's/>/\&gt;/g'
}

# RunAtLoad starts it at sign-in, and KeepAlive starts it again if it stops.
# --no-autoupdate keeps cloudflared from replacing itself while it runs.
cat > "$plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>$label</string>
    <key>ProgramArguments</key>
    <array>
        <string>$(xml "$cloudflared")</string>
        <string>tunnel</string>
        <string>--no-autoupdate</string>
        <string>--config</string>
        <string>$(xml "$config")</string>
        <string>run</string>
    </array>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <true/>
    <key>StandardOutPath</key>
    <string>$(xml "$logs/tunnel.log")</string>
    <key>StandardErrorPath</key>
    <string>$(xml "$logs/tunnel.log")</string>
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
echo "Registered '$label': cloudflared runs at sign-in and is started again if it stops."

# Cloudflare lists the tunnel's connections once cloudflared has dialled out.
connected=0
for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15; do
    sleep 2
    if "$cloudflared" tunnel info "$id" 2>/dev/null | grep -q 'CONNECTOR ID'; then
        connected=1
        break
    fi
done
if [ "$connected" = 1 ]; then
    echo "The tunnel '$tunnel' is connected to Cloudflare."
else
    echo "The tunnel '$tunnel' has not connected after 30 seconds. Its log is $logs/tunnel.log." >&2
    [ "$route" = 0 ] || echo "The host name was left where it was." >&2
    exit 1
fi

if [ "$route" = 0 ]; then
    echo "The host name $host still goes where it went. To point it at this Mac, run the same line again with --route-dns."
    exit 0
fi

if ! "$cloudflared" tunnel route dns --overwrite-dns "$id" "$host"; then
    echo "Cloudflare did not change the DNS record for $host. The tunnel is running and the host name is where it was." >&2
    exit 1
fi
echo "The host name $host now goes to this Mac, at http://$address."

# What someone with no Cloudflare session is shown, asked for once.
answer=$(curl -sS -o /dev/null -m 15 -w '%{http_code} %{redirect_url}' "https://$host/" 2>/dev/null || true)
case "$answer" in
    30?\ https://*.cloudflareaccess.com/*) echo "Asked from outside with no session, $host answers with Cloudflare Access's sign-in." ;;
    *) echo "Asked from outside with no session, $host answered ${answer%% *} and not Cloudflare Access's sign-in." >&2
       echo "If that stays so, Keystone's sign-in card is open to the internet: check the Access application for $host." >&2 ;;
esac
