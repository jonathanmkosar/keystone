# Keystone on a phone

Keystone has no app to install for this: a phone opens it in its browser, at one of three addresses. A browser at 760 pixels wide or under gets the phone's layout ([web.md](../architecture/web.md), "The phone pass").

| From | Address | What guards it | What does not work there |
| --- | --- | --- | --- |
| Anywhere | `https://<host-name>`, through the tunnel | Cloudflare Access, then Keystone's own sign-in, or Access alone when that is switched on | Nothing is left out |
| The home network | `http://<the computer's network address>:<port>` | Keystone's own sign-in with the password. No Cloudflare, no encryption | The admin's pages, setting a password with a setup code, passkeys, connecting Google, dictation and "Use my location" |
| Anywhere, on his own devices | `https://<name>.ts.net`, through Tailscale ([private-network.md](private-network.md)) | Tailscale, then Keystone's own sign-in with the password | Skipping the sign-in card, which needs Cloudflare |

The address through the tunnel also works at home. The home address is worth setting up only for when the internet is down or the tunnel is off.

## Through the tunnel

1. On a Mac, set the tunnel up: [start-on-macos.md](start-on-macos.md), "The tunnel". The host name must have a Cloudflare Access application in front of it before the step that points it at the machine.
2. If the install has the test person, take it off first: its password is published in this repo. `go run ./tools/tenant install set test_tenant.load false` stops `rebuild` from adding it again, and `go run ./tools/tenant remove <tenant-id>` says what taking away the one that is there would remove and the line to run for it. A new install made as [start-on-macos.md](start-on-macos.md) says never had one.
3. On the phone, open `https://<host-name>`, pass Cloudflare's page, and sign in. To skip Keystone's own card after Cloudflare's, see [cloudflare-access.md](cloudflare-access.md), which says first what that costs.
4. To keep it at hand, use the browser's own "Add to Home Screen".

## On the home network

Keystone listens on this computer only until it is given a second address (decision [1020](../architecture/decisions/1020-keystone-can-listen-on-a-second-address-for-the-home-network.md)).

1. On the computer Keystone runs on:

       go run ./tools/tenant install set server.also_address 0.0.0.0:8443

   Any free port will do. A port of its own, not the one the tunnel uses, keeps the two apart.
2. Let that port in from the home network only. On Windows, an inbound rule for the TCP port on private networks; a rule for the program would not follow a release to the other build. On a Mac with the firewall on, macOS may ask whether `keystone` may accept connections: the answer is yours to give.
3. Restart Keystone. It prints a second line, "Keystone is also listening on ...". If it could not listen there the line says why, and the first address goes on as before.
4. Find the computer's network address (on a Mac, System Settings, Network; on Windows, `ipconfig`). On the phone, on the same network, open `http://<that address>:8443` and sign in with the password.

What to know about it:

- **It is plain HTTP.** Whoever can listen on the network can read what passes. Use it on a network you trust, and not on one that guests share.
- **It is held to less** (decision [1021](../architecture/decisions/1021-the-home-network-address-is-held-to-less-and-an-address-the-agent-wrote-asks.md)): no admin page, and no password set with a setup code.
- **A browser keeps some things for HTTPS**: passkeys, the microphone and the phone's position. Each of those says so in its place, and works at the tunnel's address.
- **Never forward this port on the router.** From outside, use the tunnel.

To stop it: `go run ./tools/tenant install clear server.also_address`, and restart.

## When it does not open

| What you see | Where to look |
| --- | --- |
| Cloudflare's page, then an error page of Cloudflare's | The tunnel is up and Keystone is not. `~/Library/Logs/Keystone` on a Mac; the watchdog starts it within two minutes, once someone is signed in at the computer |
| An error page of Cloudflare's at once | The tunnel is down, or the computer is off or asleep |
| Nothing at the home address | The phone is on another network (a guest network counts), the port is not let in, or the computer's address changed |
| "No Keystone account" | The email Cloudflare let in is no person's here: [cloudflare-access.md](cloudflare-access.md), step 3 |
| Keystone's sign-in card and no Cloudflare page, from outside | The host name has no Access application in front. Put one there before anything else |

## A private network

A third way, for the person's own devices only, with encryption and nobody in between: [private-network.md](private-network.md).

## Tried

The tunnel's address has been the owner's everyday way in from his phone. The second address was proven on Windows (core 026). On a Mac it has not been tried: the code is the same, and macOS's own firewall question has not been seen.
