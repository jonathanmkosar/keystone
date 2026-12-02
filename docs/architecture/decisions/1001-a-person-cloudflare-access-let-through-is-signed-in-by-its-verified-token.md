# 1001. A person Cloudflare Access let through is signed in by its verified token, with no password

December 2, 2026 · decided in P2-06

## The question

The live site sits behind Cloudflare Access. A person passes Cloudflare's email-code page and then meets Keystone's own card: pick a person, type a password. The owner asked that someone who has signed in through Cloudflare is in Keystone without the second card. Three things had to be settled before that could be built:

1. What is lost when the password stops being a second step, and is that acceptable?
2. How long does the Keystone session last, beside the Access token?
3. Should signing out of Keystone also sign the person out of Cloudflare?

And one check first: does any of it break the four fixed rules or the per-person encryption (P15-06)?

## The decision

**Keystone verifies Access's token itself and opens an ordinary session for the one person whose email it carries.** `POST /api/v1/session/access` reads the `Cf-Access-Jwt-Assertion` header (the `CF_Authorization` cookie when the header is absent), checks the RS256 signature against the team's public keys, then the issuer, the audience tag, the expiry and the not-before, and only then believes the email. The plain `Cf-Access-Authenticated-User-Email` header is never read. The email is looked up in the install's list of emails, where an address belongs to one person at most (decision [1002](1002-a-persons-email-is-kept-in-keystone-json-one-person-to-an-address.md)).

**It is off as shipped, and each person is opted in by having an email.** `signin.access` is off; it does nothing without `signin.access_team_domain` and `signin.access_audience`; and a person with no email set cannot be signed in this way whatever the switch says.

**1. The password is no longer a second step, and the owner switches that on knowingly.** Today, from outside, two things are needed: the email inbox (for Cloudflare's code) and the Keystone password. With the switch on, the inbox alone is enough: whoever can read a person's email can be that person in Keystone, with their chats, their memory, the connectors signed in for them and the sites their agent's browser is signed in to. That is the cost, and it is the whole point of the ask, so it is not softened in the build. It is bounded instead:

- off by default, and switched on only from the command line or the admin account, never by a person;
- per person, by whether they have an email;
- the command that switches it on says the cost in a sentence, and so does the setting's description;
- the second step can be put back where it belongs, in Cloudflare: an Access policy that asks for more than a one-time code (an identity provider with its own second step, or a hardware key) makes Access the strong proof, and Keystone trusts exactly what Access proved. The runbook says how;
- the admin account is not reached this way: it has no email, and signs in at its own door with its own password (decision 0650).

**2. A session opened this way ends at the earlier of `signin.session_lifetime` and the token's own expiry.** Keystone does not stretch a proof past its end. When the token runs out, Cloudflare asks the person to prove themselves again (or quietly renews the token while its own session lasts), and Keystone opens a new session from the new token with nothing on the screen. So removing someone from the Access policy shuts them out of Keystone by the token's end, a day as Cloudflare ships it, not thirty days later.

**3. Signing out of Keystone also leaves Cloudflare Access.** When a request that came through Access signs out, the reply names `signin.access_sign_out_path` (`/cdn-cgi/access/logout`), and the page goes there. Without that, sign-out would do nothing: the next page load would find the Access token still good and sign the person straight back in. A person who signs out on a shared computer expects the next person not to get in. Clearing the setting keeps the page where it is, for an owner who wants sign-out to mean only "end this Keystone session".

**The fixed rules and encryption at rest are untouched.**

- Rule 1, a tenant never reads another's data: the tenant still comes from a session, and the session from a proof Keystone checked. The new proof names a person through an email that one person has; two people with one address opens neither. The tenant isolation check walks it.
- Rule 4, every call recorded: the sign-in is in the person's audit log under its own action, `POST /api/v1/session/access`, and the session's method is `cloudflare-access`.
- Rules 2 and 3 are about tools and models, and nothing here goes near them.
- P15-06: a person's data key is held by the server under the install master key. It was never made from the password (decision 0006), so a session opened without one reads the same data, and no key had to change.

## Why

- **Verify, do not trust a header.** Keystone listens on a port of this machine, and the tunnel is one way to reach it, not the only one. Anything that reaches that port directly can write any header it likes. A signature from Cloudflare's key, for this application's audience tag, is the only thing such a caller cannot make.
- **The same session as every other sign-in.** Everything downstream (the door, the audit wrap, sign-out, disabling a person, the list of devices) already works on sessions. A second kind of authenticated request would have needed each of them to learn it, and the tenant isolation proof to be made twice.
- **A door of its own, not a branch inside every request.** The token is checked once, when there is no session, and writes its own audit entry. Checking it on every request would bind the session to the token more tightly, and would also put a network-backed check on the path of every call. It can be added later for sessions with this method if a stolen Keystone cookie ever becomes the worry.
- **Fall back to the card, except for an email that is nobody's.** A token that does not verify, or keys that cannot be fetched, proves nothing, so the page shows the card: the password is still a whole proof, and a mistake in the settings never locks the owner out. A verified email that is nobody's is different. Keystone knows who it is and that they have no account, so it says so, and does not show a stranger the list of people and a password box.

## What it costs

- The inbox is the key, as above. A person whose email is taken over loses their Keystone with it, until the owner removes their email here or their address from the Access policy.
- Sign-out leaves every application of the Access team, not Keystone alone: Cloudflare offers no sign-out of one application. On a team with several applications that is more than was asked for.
- Cloudflare's end of session and Keystone's are not tied after sign-in: an admin who revokes a person in Cloudflare stops new requests at Cloudflare's edge within about half a minute, but a Keystone session already open is good until the token's own end for anyone who can reach the port without Cloudflare.
- Keystone now calls out, to the team domain, for the public keys: once an hour as shipped. When that fails, nobody is signed in through Access until it works again, and the card is shown.
- A person signed in through Access as themselves cannot use the card to be someone else on the same browser; they leave Cloudflare first.
- A person with an email and no password can now exist. Nothing asks for the password again after sign-in, so nothing breaks; they cannot sign in on the home network until they have one.
