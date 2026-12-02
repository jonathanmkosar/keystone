# P2-06. Sign-in through Cloudflare Access

Status: provisional
Lane: core + interface
Depends on: P2-02, P2-05
Owner gate: The owner's Cloudflare Access team domain and the application's audience tag, each person's email, and his go-ahead to switch it on, since it takes the password away as a second step.
Built without the gate: Everything, off by default, proven with an invented team domain, an invented audience tag and a signing key made in the tests.
Scope: A person who has passed Cloudflare Access is signed in to Keystone with no sign-in card. Keystone checks Access's signed token itself (signature against the team's public keys, audience, issuer, expiry), finds the person by the email the token carries, and opens an ordinary session. A verified email that belongs to nobody gets a plain page and no password card. With no token, the sign-in card is as it was.
Proof: Tests for a valid token, a bad signature, a wrong audience, an expired token, an unknown email and no token; the sign-in is told apart from a password sign-in in the audit log; `verify` green.

See `docs/plan/PLAN.md` ("The door", "Tenants, sign-in and secrets") for the intent, `docs/architecture/signin.md` for the sign-in this adds to, and `docs/plan/PARALLEL.md` for lanes and gates.

## Why

The owner's ask of December 2, 2026, after a review of the interface: the live site sits behind Cloudflare Access, so a person passes Cloudflare's email-code page and then meets Keystone's own card (pick a person, type a password). Someone who has signed in through Cloudflare should be in Keystone without the second card. The card stays for when Cloudflare is not in front: the home network and development.

## Plan

Branch `core/p2-06-cloudflare-access-sign-in`, cut from `reboot`.

Checked first, against the four fixed rules and encryption at rest (P15-06): nothing conflicts. A person's data key is held by the server under the install master key and is not made from their password (decision 0006, `docs/architecture/encryption.md`), so a session opened without a password reads the same data. Rule 1 holds because the tenant comes from a token Keystone verified itself, mapped through an email that at most one person may have; the session it opens is the ordinary kind, resolved as before. Rule 4 holds because the sign-in is written to the person's audit log.

**The contract** (the screen builds against it):

- `POST /api/v1/session/access`, a door route, takes no body and reads only Cloudflare's token from the request: the `Cf-Access-Jwt-Assertion` header, or the `CF_Authorization` cookie when the header is absent. It answers 200 with `{"state": ...}`:
  - `signed_in`, with `person` and `session` as `POST /api/v1/session` gives them, and the session cookie set;
  - `none`: the switch is off or the request carries no token, so the sign-in card is shown as today;
  - `no_account`, with `email` (the verified one) and `sign_out` (where to leave Cloudflare's session, when set): the plain page, and no card.
- A token that is present and does not verify is 401 `access_refused`; keys that cannot be fetched are 503 `access_unavailable`; a disabled person is 403 `disabled`. On the first two the screen shows the card, since a password is still a whole proof; on the third the plain page with the server's words.
- `DELETE /api/v1/session` gains `leave_to`: where the page goes after sign-out, set when the switch is on and the request came through Access.
- A session opened this way has `method` `cloudflare-access`.

**Server.**

- A new package, `internal/access`: reads the token from a request, fetches the team's keys from `https://<team domain>/cdn-cgi/access/certs` and keeps them, checks an RS256 signature with the standard library alone, then issuer, audience, expiry and not-before, and returns the email. No new module. It reads no setting; `internal/app` passes the values in.
- `internal/tenant`: a person's entry in `keystone.json` gains `email`; `SetEmail` refuses an address another person has, and `ByEmail` finds the one person.
- `internal/signin`: `MethodAccess` and `SignInVerified`, which opens a session that ends at the earlier of `signin.session_lifetime` and the token's own expiry. A forward migration lets `signin_sessions.method` hold the new value.
- `internal/api`: the route above, with its own audit entry in the person's log under its own action; the sign-out reply's `leave_to`.
- `tools/tenant email <tenant-id> [<email>]` sets or clears a person's email; `tenant list` shows it.
- Settings in `settings/core.json`, all for the install: `signin.access` (off), `signin.access_team_domain`, `signin.access_audience`, `signin.access_keys_cache`, `signin.access_keys_retry_after`, `signin.access_keys_timeout`, `signin.access_clock_leeway`, `signin.access_sign_out_path`.

**Screen** (`web/app`): at start, when there is no session, the page asks the access door once before showing the card; `signed_in` goes straight into the app, `no_account` and `disabled` draw the plain page, anything else the card. After sign-out the page follows `leave_to`.

**Decided here, in a decision record:** signing out of Keystone also leaves Cloudflare's session; a session opened this way never outlasts the Access token that bought it; and what is lost when the password is no longer a second step, with what stands in for it.

**Proof.** Tests in `internal/access` and `internal/api` with a signing key made in the test and a keys endpoint served on this machine: a valid token signs its person in with no card; a bad signature, a wrong audience, a wrong issuer, an expired token and the plain email header alone open nothing; an unknown email gets `no_account` and no session; no token gets `none`. The tenant isolation check gains the same walk on the shipped settings, and the new door joins its list.

**Left for the owner:** his team domain, the audience tag, each person's email and the switch. Until then the item is provisional.

## Result

Built on December 2, 2026, off as shipped; see `docs/architecture/access.md`, decisions 1000 and 1001, the runbook `docs/runbooks/cloudflare-access.md` and the journal `docs/journal/2026-12-02-core-023.md`.

Provisional: proven against a stand-in team served on this machine, with an invented team domain, an invented audience tag and a signing key made in the tests. It has never met Cloudflare's own keys or a token Cloudflare signed. The gate is the owner's: his team domain and audience tag (`go run ./tools/tenant access set`), each person's email (`go run ./tools/tenant email`), the switch (`go run ./tools/tenant access on`) with a restart, and the five live checks in the runbook. Not seen in a browser either: the plain page is built and its words are tested, but nobody has looked at it.

Changes from the plan:

- **Emails are a field of their own in `keystone.json`, `emails`, not part of a person's entry** (decision 1001). A backup carries the person's entry, so an email inside it would come back from an old backup. They are read from disk each time, so a running server sees one set from the command line.
- **`tenant access status | set | on | off` was added**, so the owner enters the team domain and the audience tag with one command that checks them as the server will, and does not edit `keystone.json` by hand. `access status` shows each person's email; `tenant list` is unchanged.
- **The door answers `none` with the switch on and a value missing**, and the server's log says which, so a half-entered setting never stops the server or locks anyone out.
- **The `tenant isolation` check walks the door** (`tools/verify/access.go`), since it is a new way to choose a tenant.

Proof: `go test ./internal/access ./internal/api ./internal/signin ./internal/tenant ./tools/tenant`, the screen's `accessWords` test, and `go run ./tools/verify` green.
