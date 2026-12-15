# P10-09. Sites the agent's browser is signed in to

Status: provisional (the owner's live check with his Yahoo account; the agent mockups, P1-05, for the screens)
Lane: agents + interface
Depends on: P10-03, P15-06
Owner gate: The live check with the owner's Yahoo account, which he signs in to himself; the agent mockups (P1-05), for the screens only.
Built without the gate: Everything, proven on a stand-in site on this machine; the screens from the tokens, provisional.
Scope: The person's signed-in sites in their database; Settings → General → Browser use → Signed-in sites; the sign-in view (a refreshing screenshot of the agent's browser taking the person's own clicks and keys, never the model's); the listed sites' cookies kept sealed in the person's folder and set at the browser's start; every click and typing on a signed-in site asking under every policy; sensitive sites; `agents.browser_signin_idle` and `agents.browser_sites_unattended`. Changes P10-03: a decision record says which parts of 0580 to 0585 still hold. `PLAN.md`'s line on browser use and phase 10's exit change with it.
Proof: Every line of the spec's proof.

See `docs/plan/SPEC-browser-sign-in.md` for the design this item delivers, `docs/briefs/browser-sign-in.md` for the owner's ask and the assumed answers, `docs/plan/PLAN.md` for the intent, and `docs/plan/PARALLEL.md` for lanes and gates.

Branch: `agents/p10-09-browser-sign-in`, cut from `reboot` at 85bf3c8. Built to the brief's recommended answers, marked provisional.

## Plan

**The contract.** Routes, all a person's own (never `Admin`, so an admin token is refused by the shell), in `internal/tools/browser`:

| Route | Does |
| --- | --- |
| `GET /api/v1/browser/sites` | The person's signed-in sites: id, domain, sensitive, added, last signed in, last used; whether browser use is on; whether a sign-in view is open. |
| `POST /api/v1/browser/sites` `{domain}` | Lists a site (a main domain); refused while browser use is off. |
| `PATCH /api/v1/browser/sites/{site}` `{sensitive}` | The sensitive switch. |
| `DELETE /api/v1/browser/sites/{site}` | Forget: the row and its sealed file go, and a running browser of the person's is closed. |
| `POST /api/v1/browser/signin` `{site}` | Opens the sign-in view for a listed site: closes the agent's browser (keeping its sign-ins), starts one with the kept cookies, opens the site's front page. One entry in the audit log. |
| `POST /api/v1/browser/signin/frame` `{events}` | The view's poll, about twice a second: hands the person's clicks, scrolls and keys since the last poll to the page (in the background, so the call's time does not depend on them) and answers with a screenshot, the address and the title. The input is one batch a poll, so the number of calls says nothing about the typing. |
| `POST /api/v1/browser/signin/done`, `.../cancel` | Done keeps the listed sites' cookies and closes; Cancel throws the session away. One entry in the audit log, naming the kept cookies, never their values. `agents.browser_signin_idle` with no input closes as Cancel. |

**Server.**

1. `browser_sites` (and `browser_site_holds`) in the person's database: a migration. `sites.go`: list, add (a main domain, `guard.CheckSite`), sensitive, forget, used.
2. Kept cookies: one file a site, `browser-sites/<site id>` in the person's files folder (`Store.FilesFolder`), always sealed with `atrest.Keys.SealFile` under the person's files key (derived from their vault's subkey for `atrest.Purpose`, the same key P15-06 uses), so a plain person's file is sealed too and a sealed person's is sealed twice. Expired cookies dropped at load.
3. The guard (lines added only): `CheckSite`, `SiteOf`, `Unblock` (a listed site's hosts off the block list for that person), `CheckCookiesFor` (a cookie of a listed site's names passes as asked for; with no sites it is `CheckCookies`).
4. The browser and the pool: the `Browser` interface gains `AllCookies`, `SetCookies` and `Input` (Chromium over the pipe; the fake in memory with a stand-in sign-in). The pool starts a person's browser signed in (the kept cookies set before the first page) unless the chat is a background task's or a scheduled run's and `agents.browser_sites_unattended` is off; keeps the listed sites' cookies when a signed-in browser closes (idle, pool close, sign-in view, Forget), not when the guard closes it; refuses the tools while the sign-in view is open.
5. The tools: a result on a signed-in site opens "Signed in to <site> as you." after the outside mark; a sign-in field on a signed-in site tells the model to ask the person to sign in again; a click or typing on a signed-in site runs only if it was decided as one for that site (a second guard against a page that moves after the decision); a sensitive site holds the chat (fixed rule 3), and in a chat held only by sensitive sites the browser opens only those sites' pages.
6. The approval decision (a small, separate change): `approval.Call.SignedIn` and `ReasonSignedIn`: a click or typing on a signed-in site asks whatever the policy, after `never`. `internal/turn/approvals.go` asks the browser which site a call acts on (`browser.SiteForCall`) and puts the site on the card: "Click “Add” (element 7) on yahoo.com, signed in as you."
7. Settings: `agents.browser_signin_idle` (10m, install, restart) and `agents.browser_sites_unattended` (true, tenant).

**Screens** (`web/app/src`, from the tokens, provisional on P1-05): Settings → General gains the heading Browser use (`agents.browser_*`), and above its rows **Signed-in sites** (`SignedInSites.tsx`): each site with when it was last used, Sign in again, Sensitive, Forget, and Add a site. **The sign-in view** (`SignInView.tsx`): the screenshot refreshing about twice a second, the person's clicks, wheel and keys relayed in batches, Done and Cancel. The words in `signInWords.ts` with a Node test.

**Proof** (stand-in site on `httptest` on this machine: a sign-in form, a session cookie, a page behind it, and a second host that sets a cookie of its own during the sign-in; the fake driver for the same everywhere):

- Go tests in `internal/tools/browser` (fake and, where installed, the real browser), `guard`, `approval` and `internal/turn`: every line of the spec's proof.
- `verify`'s `browser use` check gains lines only (`tools/verify/browsersignin.go`): it fails if a kept cookie file holds a value in plain text, if the password typed in the view reaches any log, audit entry or model call, or if a click on a signed-in site does not ask.
- Old guard and tool tests unchanged: a person with no listed sites gets the P10-03 browser.

**Left for the owner:** the live Yahoo check (Yahoo may refuse a headless browser or ask for a bot check each time), the agent mockups.

## Result

Built as planned, with one change: the sign-in view's screenshot is read from a route of its own, `GET /api/v1/browser/signin/shots/{shot}`, since the page's content policy takes no `data:` image. Everything in the spec is built and proven on a stand-in site on this machine, with the fake driver and with the real browser (Edge on Windows 11): the view relays the person's keys and the password is in no log, audit entry, model call or plain file; after Done a new browser opens the page behind the sign-in, after Forget it is signed out and the file is gone; only the listed site's cookies are kept, sealed, no value in plain text; a click on the site asks under `always` in a chat that has read nothing, declined nothing is sent; the password field is still refused; an unlisted cookie closes the browser; another person never gets the site; a scheduled run reads it with `agents.browser_sites_unattended` on and is signed out with it off; a sensitive site holds the chat. `verify`'s `browser use` check gains `tools/verify/browsersignin.go`. `docs/architecture/browser-use.md` ("Signed-in sites"), decisions 0850 to 0855, journal `docs/journal/2026-11-28-agents-022.md`.

Provisional: the owner's live check (he adds `yahoo.com` and signs in himself; Yahoo may refuse a headless browser or ask for a bot check each time, and the check says which), the brief's recommended answers, and the screens (P1-05).
