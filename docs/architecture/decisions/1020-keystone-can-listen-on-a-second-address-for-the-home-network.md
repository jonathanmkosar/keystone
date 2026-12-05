# 1020. Keystone can listen on a second address, for the home network

December 4, 2026 · decided with the owner

## The question

The owner wants to open Keystone from other devices at home, at this computer's network address and a port, as well as through the domain. Keystone listens on one address, `127.0.0.1:9080`, which the tunnel, the watchdog, the release script and its smoke checks all use. How does it also answer on the home network?

## The decision

**A second address, the install setting `server.also_address`** (empty by default, read once at start). When it is set, `keystone serve` listens there too, with the same server and handler, and prints a second line, "Keystone is also listening on ...". The first address is unchanged, so the tunnel, the watchdog and the release script go on as before.

A second address that cannot be listened on (taken, or an address the machine no longer has) is said in a line and left out. The first address keeps serving: the domain must not go down because of the home network.

`0.0.0.0:9080` is the value for "this computer on any network it is on". Windows lets a wildcard listener share a port with the loopback one, and a request to `127.0.0.1` still reaches the loopback listener.

## Why

- Changing `server.address` to `0.0.0.0` would break the watchdog and the smoke checks, which connect to the address they are given, and Windows does not connect to `0.0.0.0`.
- A setting, not a flag in the scripts, because it is a value the owner may change, and it can be set from the admin's settings screen.

## What it costs

- That address is reached over plain HTTP, with no Cloudflare sign-in in front. Keystone's own sign-in (password) guards it, as it does on this machine. Anyone on the home network can reach the sign-in screen.
- Passkeys work only over HTTPS or on this machine, so on another device sign in with the password. Google cannot send a browser back to a network address, so connect Google from the HTTPS address.
- Windows Firewall must let the port in on private networks. A rule for the program would not follow a release, which switches between `bin\a` and `bin\b`, so the rule is for the TCP port.
