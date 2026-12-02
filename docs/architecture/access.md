# Sign-in through Cloudflare Access

Folders: `internal/access`, `internal/access/accesstest`, and the door in `internal/api/access.go`

A person who has passed Cloudflare Access is signed in to Keystone with no sign-in card (P2-06). Keystone checks the signed token Access puts on the request, finds the one person whose email it carries, and opens an ordinary session ([signin.md](signin.md)). It is off as shipped. Decision [1000](decisions/1000-a-person-cloudflare-access-let-through-is-signed-in-by-its-verified-token.md) says what was weighed: the password is no longer a second step, so whoever can pass Access as a person's email is that person here.

The sign-in card is unchanged, and is what a person meets whenever no Access token arrives: on the home network and in development.

Provisional: built and proven against a stand-in team with a signing key made in the tests. The owner's real team domain and audience tag have never been used with it. The runbook is [cloudflare-access.md](../runbooks/cloudflare-access.md).

## What happens

```mermaid
flowchart TD
    A[The page loads with no Keystone session] --> B[POST /api/v1/session/access]
    B --> C{Switch on, and a token on the request?}
    C -- no --> CARD[state none: the sign-in card, as ever]
    C -- yes --> D{Signature, issuer, audience, expiry}
    D -- keys cannot be fetched --> U[503 access_unavailable: the card]
    D -- refused --> R[401 access_refused: the card]
    D -- good --> E{The email is one person's?}
    E -- no --> N[state no_account: the plain page, no card]
    E -- yes --> F{Disabled?}
    F -- yes --> X[403 disabled: the plain page]
    F -- no --> S[A session, the cookie, an audit entry: straight into the app]
```

1. The page asks who is signed in (`GET /api/v1/session`). With no session it asks the Access door once, before it shows anything.
2. The door reads the token from the `Cf-Access-Jwt-Assertion` header, or from the `CF_Authorization` cookie when the header is absent. It reads nothing else: no body, and never the `Cf-Access-Authenticated-User-Email` header, which anyone who reaches Keystone without passing Cloudflare can write.
3. `access.Verifier.Verify` checks the token (below) and returns the email.
4. `tenant.Install.ByEmail` finds the one person with that email ([tenants.md](tenants.md)).
5. `signin.SignInVerified` opens a session with the method `cloudflare-access`, and the door sets the same cookie a password sign-in sets.

## What is checked

In this order, and the email is believed only after all of it:

| Check | Refused when |
| --- | --- |
| Shape | The token is not three parts, or is longer than 16 KiB. |
| Algorithm | It is not `RS256`. A token cannot choose a weaker check for itself; `none` and the shared-secret algorithms are refused before any key is looked at. |
| Key | Its key id is not among the team's public keys. |
| Signature | It does not match that key (RSA PKCS #1 v1.5 over SHA-256, from the standard library). |
| Issuer | `iss` is not exactly `https://` and `signin.access_team_domain`. |
| Audience | `aud`, a list or one string, does not hold `signin.access_audience`: a token for another application of the same team. |
| Expiry | `exp` is missing, or passed more than `signin.access_clock_leeway` ago. |
| Not before | `nbf` or `iat` is more than the leeway in the future. |
| Kind | `type` is there and is not `app`: the team's own session token is not an application's. |
| Person | `email` is missing or not an address. A service token names a program, not a person. |

A refusal is `access.ErrRefused` wrapping the reason. The reason goes to the server's log and never to the caller, who gets 401 `access_refused` and no more.

## The team's keys

`Verifier` fetches the public keys from `https://<team domain>/cdn-cgi/access/certs`, reads the `keys` list (JSON Web Keys), and keeps the RSA signing keys of 2048 bits or more by key id.

- Kept keys are used for `signin.access_keys_cache` (an hour) and then fetched again. Older keys are never used: if the fetch fails, nobody is signed in through Access until it works, and the page shows the card. A key the team has withdrawn stops working here within that time.
- A token that names a key the kept set does not hold sets off one fetch, since Cloudflare rotates its keys about every six weeks and keeps the old one good for a week.
- Two fetches are at least `signin.access_keys_retry_after` (a minute) apart, after a failure and for unknown key ids alike, so forged tokens cannot make Keystone call Cloudflare for each one.
- A fetch takes at most `signin.access_keys_timeout`, reads at most 1 MiB, and follows no redirect: keys come from the team domain and nowhere else.

Keys that cannot be fetched are `access.ErrKeys`, and the door answers 503 `access_unavailable`.

## The door

`POST /api/v1/session/access` is a door route: it is served before anyone has signed in, and is on the list in `tools/verify`. It answers 200 with a state:

| `state` | When | With |
| --- | --- | --- |
| `signed_in` | The token verified and its email is one person's. | `person`, `session` (as `POST /api/v1/session` gives them), and the session cookie. |
| `none` | The switch is off, or the request carries no token. Nothing was tried. | |
| `no_account` | The token verified and its email is nobody's. No session. | `email`, the verified address, and `sign_out`, the path that ends Cloudflare's session. |

And refuses with the usual error body:

| Status | `code` | When |
| --- | --- | --- |
| 401 | `access_refused` | A token that does not verify, or one that ended between the check and the session. |
| 503 | `access_unavailable` | The team's keys could not be fetched. |
| 403 | `disabled` | The admin has disabled the person. |

Like the password's door it is outside `audit.Wrap`, because the call has no session yet, and writes its own entry in the audit log of the person the token was for: kind `api`, actor `person`, action `POST /api/v1/session/access`. That action is how this sign-in is told from a password's, whose action is `POST /api/v1/session`; the session's `method`, `cloudflare-access`, says the same. A sign-in that cannot be recorded does not stand. A refused token and an email that is nobody's have no person's log to go in and are noted in the server's log, the address cut to its first letter and its domain. The token itself is in no log.

`DELETE /api/v1/session` now also answers `leave_to` when the switch is on and the request carried an Access token: `signin.access_sign_out_path`. Cloudflare ends the person's session for every application of the team there.

## The session

`signin.SignInVerified(store, method, until, options)` opens it. It ends at the earlier of `signin.session_lifetime` from now and `until`, the token's own expiry, so it never outlasts the proof that bought it. No password is looked at and the count of wrong passwords is left alone. A disabled person is refused in the same statement as at every sign-in. The method is stored on the session row; the migration `20261202T150000_access_sign_in.sql` makes the table again with the third method and carries every session over.

From there it is a session like any other: `signin.Resolve` on every route, sign-out, expiry, and ending when the person is disabled or their password is set.

## The screen

In `web/app/src`: `accessWords.ts` reads the door's answer and holds the words, with no imports, tested by `npm test` (`test/accessWords.test.ts`); `AccessPage.tsx` is the plain page; `App.tsx` asks the door when there is no session and follows `leave_to` after sign-out; `api.ts` has the two calls, and `leavingTo`, which gives the sign-out's path once.

| The door said | The page shows |
| --- | --- |
| `signed_in` | The app. No card is ever drawn. |
| `none`, 401, 503, or anything it does not know | The sign-in card, as before. A password is a whole proof by itself. |
| `no_account` | "No Keystone account": the address, a sentence on what to do, and "Use a different email", a link to `sign_out`. No list of people and no password box. |
| 403 `disabled` | The same plain page with the server's words. |

The page is only ever sent to a path on its own site: `sitePath` drops anything that is not one, and the server's setting is held to the same shape.

## Each person's email

A person is found by an email kept in `keystone.json` under `emails`, one person to an address (decision [1001](decisions/1001-a-persons-email-is-kept-in-keystone-json-one-person-to-an-address.md), [tenants.md](tenants.md)). A person with no email cannot be signed in this way, so giving a person an email is what opts them in.

## Settings

All in `settings/core.json`, all for the install, all read at start.

| Key | Default | Meaning |
| --- | --- | --- |
| `signin.access` | false | The switch. |
| `signin.access_team_domain` | empty | The team's host, such as `example-team.cloudflareaccess.com`. A pasted `https://` and closing slash are dropped. |
| `signin.access_audience` | empty | The Access application's audience (AUD) tag. An id, not a key. |
| `signin.access_keys_cache` | 1h | How long fetched keys are used. |
| `signin.access_keys_retry_after` | 1m | The least time between two fetches. |
| `signin.access_keys_timeout` | 5s | How long one fetch may take. |
| `signin.access_clock_leeway` | 30s | How far the two clocks may differ. |
| `signin.access_sign_out_path` | `/cdn-cgi/access/logout` | Where the page goes after sign-out. Empty keeps it where it is. |

The switch on with the team domain or the audience tag missing does not stop the server and does not open the door: `app` notes it in the server's log and leaves Access off. `internal/access` reads no setting itself; `app.ReadConfig` passes the values in.

## The commands

`go run ./tools/tenant email <tenant-id> [<email>]` sets a person's email, or with none takes it away. `go run ./tools/tenant access status | set <team-domain> <audience-tag> | on | off` shows and keeps the install's three values; `on` refuses until the other two are whole, and says what it costs. See [tools.md](tools.md).

## What this does not do

- It does not make Keystone refuse requests that did not come through Cloudflare. The card still answers on the port, as it must for the home network. Closing the port to everything but the tunnel is the machine's firewall's work.
- It does not reach the admin account, which has no email and signs in at its own door ([admin.md](admin.md)).
- It does not check the token again after sign-in. A session ends with its token at the latest; Cloudflare ending a person's session earlier is seen at Cloudflare's edge, not here.
- No screen sets a person's email yet.

## Checked by

- `go test ./internal/access`: a good token names its person; seventeen kinds of bad one are refused, among them a bad signature, changed claims, `alg: none`, a wrong audience, a wrong issuer, an expired token and a service token; the leeway; keys kept, fetched again when old or unknown, and never more often than the retry time; old keys not used when the team cannot be reached; the plain email header never read.
- `go test ./internal/api`: a valid token signs its person in with the cookie, an audit entry under its own action and none in anyone else's log, ending with the token; a bad signature, a wrong audience, a wrong issuer and an expired token get 401 and leave no session and no audit entry; the email header alone gets `none`; an unknown email gets `no_account` and no session; no token gets `none` with the card's door working as before; keys down gets 503; a disabled person 403; sign-out names where to leave Cloudflare.
- `go test ./internal/signin` and `./internal/tenant`: the session's end, the methods refused, the email's one-to-one rule, and an email set by another program seen and kept.
- The `tenant isolation` check in `verify` (`tools/verify/access.go`): on the real handler with the shipped settings, each person's token opens that person and no other, nine things that are not a verified token for a person open nothing, one email cannot be two people's, and as shipped the switch is off and a good token opens nothing.
