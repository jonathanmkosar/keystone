# 1031. On a Mac Keystone has a tunnel of its own, and the host name moves in a step of its own

December 18, 2026 · decided in P22-17

## The question

The owner stopped Keystone on the PC and asked for his host name to reach Keystone on the Mac mini. On Windows, `route-tunnel-host.ps1` changes one rule in the file of the machine's one `cloudflared` service. The Mac already ran a tunnel, for another program of the owner's, whose setup script writes that tunnel's file afresh with its one rule each time it runs. The tunnel Keystone used on the PC has its credentials on the PC. Where does Keystone's rule go on a Mac, and what moves the host name?

## The decision

**Keystone gets a tunnel of its own**, made by `tools/macos/install-tunnel.sh`: a named tunnel, a file `~/.cloudflared/<name>.yml` with one rule from the host name to Keystone's address and 404 for the rest, and a launchd agent, `local.keystone.tunnel`, that runs `cloudflared` for the signed-in person and is kept alive by launchd. The script never opens another tunnel's file or agent.

**A tunnel whose credentials are on another machine is refused, not replaced.** The script says another machine made it and asks for another name. It does not delete a tunnel and does not copy credentials.

**The host name moves only with `--route-dns`**, after the tunnel is listed as connected. Without the flag the script makes and runs the tunnel and says the host name still goes where it went. With it, the DNS record is replaced, and the host is asked once with no session: the script says whether Cloudflare Access's sign-in answered.

**`cloudflared` can be made a second lock.** `--access-team` and `--access-aud` together write the tunnel's own check that a request has passed that Cloudflare Access application. It is off unless both are given.

**The agent is kept alive by launchd** (`KeepAlive`), unlike the server's (decision [1029](1029-on-macos-a-launchd-agent-runs-the-start-script-and-only-this-checkouts-keystone-is-stopped.md)). Nothing holds a tunnel down on purpose: a release stops the server, and the tunnel answers 502 for those seconds, as on Windows.

## Why

- A rule added to the other program's file would be gone the next time that program's setup ran, with nothing to say so.
- One tunnel to a program means either can be stopped, moved or removed without the other noticing. The cost is one more small process.
- The tunnel on the other machine is left whole, so pointing the host name back is one command and needs nothing rebuilt.
- Making the tunnel and moving the host name are different in kind. The first can be looked at for as long as wanted. The second is the moment the outside reaches a new machine, so it is asked for by name.
- The Access application at Cloudflare is one setting in a dashboard. With the second lock, removing or loosening it by mistake still lets nobody through to Keystone.

## What it costs

- **With the second lock, a path opened to everyone by an Access bypass rule is refused at the Mac**: a share link meant for someone outside (P10-04) would not open. The options are taken off and the first step run again when that is wanted.
- The script reads the account's tunnels and changes a DNS record with the Cloudflare sign-in kept in `~/.cloudflared/cert.pem`. That sign-in is made once in a browser by the owner; the script cannot make it.
- A DNS record that was there for the host name is replaced without being kept. Pointing back needs the other tunnel's name, which `cloudflared tunnel list` shows.
- The tunnel runs only while the person is signed in at the Mac, as the server does.
- `cloudflared` is not updated by this: `--no-autoupdate` keeps it from replacing itself while it runs. Updating it is by hand.
- Tried by hand on one Mac, with a stand-in `cloudflared` for the refusals and the owner's account for the rest. No check in `verify` runs it.
