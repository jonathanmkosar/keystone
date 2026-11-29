# Spec: sites the agent's browser is signed in to

Written from `docs/briefs/browser-sign-in.md`. The item is P10-09. It changes P10-03 (browser use, decisions 0580 to 0585) and `PLAN.md`'s line on browser use: the browser may now hold a sign-in, but only one the person made themselves, for a site they listed.

The first use is the owner's: Yahoo Fantasy Football, reading his league and changing his roster.

## Signed-in sites

- A person's list of sites, each a main domain (`yahoo.com`) that covers every name under it, kept in their database: domain, when added, when last signed in and last used, and whether it is sensitive.
- Settings → General → Browser use gains **Signed-in sites**: each site with when it was last used, **Sign in again**, **Sensitive** and **Forget**; and **Add a site**.
- A listed site's hosts are taken off the block list for that person only. A site cannot be listed while browser use is off.

## Signing in

1. **Add a site** or **Sign in again** opens the **sign-in view**: Keystone starts the agent's browser for that person, opens the site's front page, and shows it as a screenshot that refreshes about twice a second.
2. The person's own clicks, scrolls and keys on the screenshot are sent to the page (the devtools pipe's input events). The model is not in this loop and is told nothing while it is open.
3. The person signs in as they would anywhere: their password, their code, any bot check. Keystone never stores what they type, never writes it to a log, and never shows it to a model.
4. **Done** keeps the sign-in (below) and closes the view. **Cancel** throws it away. The view closes by itself after `agents.browser_signin_idle` with nothing done, as Cancel.

The sign-in view is a person's page, not a tool: the agent cannot open it, and no approval card stands in for it.

## What is kept

- When the browser closes (Done, the end of a turn's browser use, or the pool's idle close), Keystone reads the browser's cookies over the devtools pipe and keeps **only those for a listed site's names**, sealed in the person's folder under their files key (P15-06), one sealed file a site. Nothing else of the profile is kept: the profile is still made new at each start and removed at close.
- When the browser starts for a turn, the kept cookies of the listed sites are set before the first page is opened. `guard.CheckCookies` takes them as asked for.
- A cookie the site ends, or that expires, is dropped. **Forget** removes the site's sealed file and its row, and logs the person out of nothing at the site itself (the site's own sign-out is the person's to do).

## The agent on a signed-in site

- It opens and reads pages as before. A result from a signed-in site says so in its first line: "Signed in to yahoo.com as you."
- **Every click and every typing on a signed-in site asks**, under every policy, including `always` and in a chat that has read nothing. The card names the site and says the agent acts as the person there: "Click “Add” (element 7) on yahoo.com, signed in as you."
- It still never types into a password, payment, one-time-code or sign-in field, never presses the button of a form that holds a password, and never solves a bot check. A page that asks for one tells the model to ask the person to sign in again.
- A cookie for a site that is not listed still closes the browser.
- A scheduled run or background task may read a signed-in site while `agents.browser_sites_unattended` is on. Its clicks and typing wait for approval as any unattended side effect does.
- A site marked sensitive makes the chat that reads it sensitive: its later calls go only to models marked local or trusted (fixed rule 3), as recalled sensitive content does.

## The audit log

- The sign-in view writes one entry when it opens and one when it closes (kept or thrown away, and which cookie names were kept, never their values). The person's typing in it is never recorded, not even its length.
- The agent's calls are recorded as every tool call is (fixed rule 4). A typed text the agent sends is in the entry, as today.

## Settings

| Key | Default | Scope | Meaning |
| --- | --- | --- | --- |
| `agents.browser_signin_idle` | 10m | install | The sign-in view closes, as Cancel, after this long with nothing done. |
| `agents.browser_sites_unattended` | true | tenant | Scheduled runs and background tasks may read signed-in sites; their clicks and typing still ask. |

## Proof

On a stand-in site on this machine with a sign-in form, a session cookie and a page behind it:

- The sign-in view sends the person's clicks and keys to the page; the password typed is in no log, no audit entry, no model call and no file but the site's sealed cookies.
- After Done, a new browser for a turn opens the page behind the sign-in without signing in; after Forget it is signed out, and the sealed file is gone.
- The kept cookies are only the listed site's: a cookie set by another site during the sign-in is not kept.
- The sealed file holds no cookie value in plain text.
- On the signed-in site, a click asks under `always` and in a chat that has read nothing; declined, nothing is sent.
- The agent still refuses to type into the site's password field.
- A cookie for an unlisted site closes the browser, as before.
- One person's signed-in site is never used for another (fixed rule 1).
- A scheduled run reads the page behind the sign-in, and its click waits for approval; with `agents.browser_sites_unattended` off, the site is not signed in for it.
- A sensitive site makes the chat's next call go only to a local or trusted model.

## Owner gate

- The live check: the owner adds `yahoo.com`, signs in himself in the sign-in view, and asks for his league's news and one roster change, which he approves. Yahoo may refuse a headless browser or ask for a bot check each time; the live check says which, and a decision follows if it does.
- The agent mockups (P1-05), for the sign-in view and the Signed-in sites rows.

## Not in this item

- Yahoo's Fantasy Sports API as a connector: not chosen (the brief).
- Passkeys: the browser's virtual authenticator stays empty, so a site that needs a passkey cannot be signed in to yet.
- Reading the person's own browsers' cookies: never.
