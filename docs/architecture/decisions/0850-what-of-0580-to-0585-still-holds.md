# 0850. What of decisions 0580 to 0585 still holds

November 28, 2026 · decided in P10-09

## The question

P10-03 built the agent's browser to hold none of the person's sign-ins (decisions 0580 to 0585). P10-09 lets it hold a sign-in the person makes themselves, for a site they list. Which parts of the six decisions still hold, and which are changed?

## The decision

- **0580 (driven over its devtools pipe, ended with Keystone) holds** unchanged. The sign-in view drives the same browser over the same pipe: the person's clicks, scrolls and keys are the pipe's input events (`Input.dispatchMouseEvent`, `Input.dispatchKeyEvent`), and the kept cookies are read and set with `Storage.getCookies` and `Storage.setCookies`. No port, no window on the server's screen, nothing added to `go.mod`.
- **0581 (every request decided, a page sends only on an approved click) holds**, with two additions. The block list a person's browser is decided with is the install's with that person's listed sites' names taken off (`guard.Unblock`); an entry above a listed site stays. And while the sign-in view is open the person drives the browser, so its requests may send (the person's own click is their consent); the host rule (public addresses only) still decides every request of it.
- **0582 (one browser per person, a fresh profile in their folder, no cookie but its own) is changed in one part.** Still one browser per person, still a profile made new and empty at each start in `browser-profile` and removed at close, still checked empty before anything is set. What changes: when the browser starts for a turn, the kept cookies of the listed sites are set before the first page, and a cookie of a listed site's names passes as one the browser asked for (`guard.CheckCookiesFor`). A cookie of any other site still closes the browser. A person with no listed site gets exactly the browser of 0582: with no sites every new guard function is the one it stands beside. Nothing else of the profile is kept: only the listed sites' cookies, sealed (decision 0852).
- **0583 (a click names its element, only its label is touched) holds** unchanged, and a click or a typing on a signed-in site now also runs only if the turn decided it as one there (decision 0853).
- **0584 (screenshots in the database, under their step) holds** for the agent's screenshots. The sign-in view's screenshots are never kept: each poll's image goes to the person's page and nowhere else.
- **0585 (off until each person switches it on) holds.** A site cannot be listed, and the sign-in view does not open, while browser use is off.
- **The plan's words change**: `PLAN.md`'s browser line said the profile "holds none of the person's sign-ins". It now holds a sign-in only for a site the person listed and signed in to themselves, and acts on it only under the approval policy. That was the plan's intent, not a fixed rule; the four fixed rules are unchanged.

## Why

- Each part of 0580 to 0585 that keeps a page from acting by itself is still true: the pipe, the request rule, the click rule, the switch. What the owner asked for is one thing: that a sign-in he makes stays with the agent's browser. So the one decision that said "no cookie but its own" is the one that changes, and only for the sites he lists.

## What it costs

- The profile is no longer always empty of the person's: for a listed site it holds the person's session for the browser's lifetime. Every click and typing there asks (0853), and the session is in the person's folder only sealed (0852).
