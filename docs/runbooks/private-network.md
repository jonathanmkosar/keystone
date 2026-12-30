# Keystone at a private address

For the owner. After this, his phone opens Keystone at an `https` address that only his own devices can reach, with nobody in between who can read what passes. It uses Tailscale, whose app is on the Mac and on the phone. Nothing here is kept in the repo: the address has the name of his own network in it.

It stands beside the tunnel ([phone.md](phone.md)). Both can be on.

## Set it up

1. Install Tailscale on the Mac and on the phone, and sign in to the same account on both. On the phone, allow the VPN it asks for.
2. In Tailscale's admin page, under DNS, switch on MagicDNS and HTTPS certificates. The certificate's name is public: it holds the Mac's name and the network's, so give the Mac a name that says nothing.
3. On the Mac:

       tailscale serve --bg 9080

   It prints the address, `https://<the Mac's name>.<the network's name>.ts.net`. It is kept, and is back after a restart.
4. On the phone, with Tailscale on, open that address, or put it in the Keystone app as its server, and sign in with the password.

`tailscale serve status` says what is served. "(tailnet only)" beside the address is what it should say.

## Serve, not Funnel

`tailscale funnel` gives the same address to the whole internet. Then anyone who finds it is at Keystone's sign-in. The phone does not need it: with Tailscale's app on, Serve works on any connection. To close it: `tailscale funnel reset`, then step 3 again.

## The lock

Whoever gets into the Tailscale account can add a device, and that device reaches Keystone's sign-in. Tailnet Lock makes the Mac or the phone sign each new device first.

1. On the Mac, `tailscale lock` prints the Mac's key. The phone's is in its app, under Tailnet Lock.
2. In the admin page, Device management, switch on Tailnet Lock with both as signing devices. It gives the command to run on the Mac.
3. **Write down the disablement secrets it prints, off this computer.** Without one, a lost Mac and phone lock him out of his own network.

`tailscale lock status` says whether it is on.

## When it does not open

| What you see | Where to look |
| --- | --- |
| Nothing, on the phone | Tailscale is off there, or signed in to another account |
| A certificate warning | HTTPS certificates are off in the admin page (step 2) |
| Error 502 | Tailscale is up and Keystone is not. The watchdog starts it within two minutes |

## Tried

On December 30, 2026 the owner's Mac said it serves Keystone's port to his own network only. The lock has not been tried.
