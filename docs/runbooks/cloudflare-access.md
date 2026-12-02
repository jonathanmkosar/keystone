# Sign in through Cloudflare Access

For the owner. After this, a person who has passed Cloudflare Access is in Keystone with no sign-in card. [access.md](../architecture/access.md) says how it works, and decision [1000](../architecture/decisions/1000-a-person-cloudflare-access-let-through-is-signed-in-by-its-verified-token.md) what it costs.

**Read this first.** With this on, the Keystone password is no longer a second step from outside. Whoever can pass Cloudflare Access as a person's email is that person in Keystone. With a one-time code by email as the Access login, that means whoever can read the person's inbox. If that is not acceptable, make Access itself ask for more (step 6) before switching this on, or leave it off.

Nothing here is kept in the repo. The team domain, the audience tag and the emails go in `data/keystone.json` on this machine.

## 1. Find the two values in Cloudflare

In the Cloudflare dashboard, under Zero Trust:

- **The team domain.** Settings, Custom Pages: the team domain, of the form `<your-team-name>.cloudflareaccess.com`.
- **The audience tag.** Access, Applications, the application that sits in front of Keystone, Overview: the Application Audience (AUD) Tag, a long run of letters and digits. It is an id, not a key.

## 2. Give them to Keystone

    go run ./tools/tenant access set <team-domain> <audience-tag>

It checks both as the server will and keeps them. A pasted `https://` in front of the team domain is dropped.

## 3. Give each person their email

The email must be the one the person types at Cloudflare's page: the address the Access policy lets in.

    go run ./tools/tenant list
    go run ./tools/tenant email <tenant-id> <email>

One person to an address: the command refuses an email another person has. A person with no email is never signed in this way and keeps using the card. `go run ./tools/tenant email <tenant-id>` with no email takes one away.

## 4. Switch it on and restart

    go run ./tools/tenant access on
    powershell -NoProfile -ExecutionPolicy Bypass -File tools\windows\release-keystone.ps1 -Address 127.0.0.1:9080

`go run ./tools/tenant access status` shows what is kept and each person's email. The settings are read at start, so nothing changes until the restart. Emails are different: a running server sees a new one at the next sign-in.

## 5. Check it

1. From outside the home network, open Keystone in a private window. Pass Cloudflare's page. Keystone should open with no card.
2. Settings, Audit log: the newest sign-in has the action `POST /api/v1/session/access`. A password sign-in is `POST /api/v1/session`.
3. Sign out. The page should go to Cloudflare's sign-out, and opening Keystone again should ask Cloudflare for a code.
4. On the home network, at the machine's own address, the sign-in card should be there as before, and the password should work.
5. If a second address is let in by the Access policy and has no email in Keystone, it should see "No Keystone account" and no password box.

If the card still appears from outside, the server's log says why in one line that starts "sign-in through Cloudflare Access": the token was refused (a wrong team domain or audience tag is the usual cause), the keys could not be fetched, or the switch is on with a value missing.

## 6. Make Access the strong proof (recommended)

Since Access is now the only proof from outside, it is worth more than an emailed code:

- In the Access application's policy, require a login method with a second step of its own (an identity provider such as Google or GitHub with two-step verification on), not the one-time PIN alone.
- Keep the policy to the exact addresses of the people on this install.
- Keep the application's session short enough that removing someone takes effect soon: a Keystone session opened this way ends when its Access token does, a day as Cloudflare ships it.

## Switch it off

    go run ./tools/tenant access off

and restart. Everyone is back to the card. Sessions already open stay until they end or the person signs out; `go run ./tools/tenant password <tenant-id>` ends every session a person has.

## What it does not do

It does not stop requests that reach port 9080 without passing Cloudflare: those meet the sign-in card, as on the home network. Keep that port closed to everything but this machine and the tunnel.
