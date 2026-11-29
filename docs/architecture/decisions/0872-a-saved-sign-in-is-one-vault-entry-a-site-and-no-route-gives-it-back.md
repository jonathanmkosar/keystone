# 0872. A saved sign-in is one vault entry a site, and no route gives it back

November 28, 2026 · decided in P10-10

## The question

Where is a site's user name and password kept, who reads it, and how does the person change or remove it?

## The decision

- In the **person's own vault** (P2-03, `internal/secrets`), one entry a site: `site.<domain>` (a digest of the domain for a name too long for the vault's 100 characters), holding a small JSON of the site, the user name and the password. The vault seals it with the person's data key under the install's master key, as it seals their provider keys, so it is never in plain text on disk and another person's vault does not open it (fixed rule 1).
- **Read only by the code that types it** (`savedPassword` in `internal/tools/browser/password.go`, called by `browser_sign_in`). No route returns it, not even to the person: Signed-in sites shows "Password saved", and Change password asks for both values again.
- **Saved by the card's route** when Remember is on (the default), and by Change password (`PUT /api/v1/browser/sites/{site}/password`); saving lists the site in Signed-in sites. **Removed** by Remove password (`DELETE …/password`) and by Forget, with the cookies. Each save and removal writes one audit entry, "browser password saved" or "browser password removed", naming the site and no value.
- Signed-in sites marks which sites have one from the vault's names alone; no value is read to draw the screen.
- Bounds of its shape: a user name of 1 to 320 characters, a password of 1 to 1,024 bytes, no control characters; errors never quote either.

## Why

- The vault is the one place Keystone already keeps a person's secrets, with its standing check (`no keys in output`) and its keeper, and it moves with a backup. A table of its own would need its own sealing and its own checks.

## What it costs

- A saved password is as safe as the person's vault, which is as safe as the install's keeper (decision 0006). A person who keeps none turns Remember off on the card.
