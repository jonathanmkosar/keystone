# 1001. A person's email is kept in keystone.json, one person to an address

December 2, 2026 · decided in P2-06

## The question

A verified Cloudflare Access token carries an email, and Keystone must find its one person (decision [1000](1000-a-person-cloudflare-access-let-through-is-signed-in-by-its-verified-token.md)). People had no email: a person is a tenant with an id and a name in `keystone.json`, and everything else in their own database. Where does the email go, and who may set it?

## The decision

- **In `keystone.json`, in a field of its own**, `emails`: an object of tenant id to address, beside the list of people and the install's setting values. Not in the person's entry in the list, and not in the person's database.
- **Kept and compared trimmed and in lower case.** `tenant.CleanEmail` refuses what is plainly not an address and does not try to say what a mail server would take.
- **One person to an address.** `Install.SetEmail` refuses an address another person has (`ErrEmailTaken`). `Install.ByEmail` finds nobody when two people have one address, which can only happen by editing the file by hand, and nobody for an address kept under an id that is no longer a person.
- **Read from disk each time**, as the install's setting values are, so an address set from the command line is seen by a running server at the next sign-in. A save by the running server takes the emails from disk first, so it never writes an older copy back.
- **Set from the command line alone**, for now: `go run ./tools/tenant email <tenant-id> [<email>]`. Not by the person from the browser, and not yet from the admin's People screen.

## Why

- **It is the install's record of who signs in as whom, not the person's data.** Looking a person up by email from inside each person's database would mean opening every person's store, at a door with no session, to find one. The door opens one tenant's folder (PLAN, "The door"); the list of people is what it may read first.
- **A field of its own, not a field of the person's entry.** A backup carries the person's entry, and a restore puts it back as the backup had it (`Install.place`). An email inside it would come back from an old backup, possibly onto an address that has since been given to someone else. Emails stay out of backups altogether.
- **Not the person's to change.** An email decides which inbox opens the account. Letting a signed-in person change it from the browser would let whoever holds a stolen session move the account to their own inbox and keep it.
- **One to one, or the email chooses nothing.** The first fixed rule rests on the tenant coming from a proof. An address two people share would make the proof name two tenants, and any rule for picking one would be a way to be signed in as someone else.

## What it costs

- The addresses are plain text in `keystone.json`, as people's names are, and are not sealed by encryption at rest, which covers each person's folder.
- An admin account cannot set an email from its People screen yet, so the owner needs the command line once per person. A screen for it is a small follow-up, and an email is among the "numbers and settings" an admin may see of a person (A2).
- A restored person keeps whatever email the install has for their id, and has none on an install that never had them.
