# 0854. A sensitive site holds the chat, and in that chat the browser opens only that site

November 28, 2026 · decided in P10-09

## The question

A site the person marks sensitive must hold the chat that reads it to local or trusted models (fixed rule 3), as recalled sensitive content does. But a held chat has no browser (P10-03), which would end a signed-in site's use at its first page. How do the two meet?

## The decision

- **The hold is recall's.** After a call whose page is on a sensitive signed-in site, the browser holds the chat with `recall.Hold`, in the turn running in it, before the result goes back to the model, so the chat's next call is marked sensitive for routing. A page that cannot hold its chat is not given: the call answers that the chat could not be held.
- **The browser notes the hold**, in `browser_site_holds` (the turn, the chat, the site), unless the turn was held already by something else.
- **A chat held by sensitive sites alone keeps the browser for those sites.** Every sensitive row of the chat in `turn_recall` must be a turn the browser held, with no record of recall's; then `browser_open` opens only addresses under those sites, and the other tools run as before. A chat held by anything else (a sensitive space, an attached chat, a task's marks) has no browser, exactly as P10-03 built it.
- **Off as shipped**, a switch for each site (the brief's recommended answer, provisional).

## Why

- Rule 3 is about where the chat's words go next; recall's hold already says that to the router, so nothing new is built for it.
- P10-03 took the browser away from a held chat because the browser sends addresses and words outside Keystone. Sending a sensitive site's own words back to that same site sends them nowhere new; sending them anywhere else is what stays refused.

## What it costs

- A turn held by a sensitive site and then, in the same turn, by a lookup that writes no record is read as held by the site alone, so the browser still opens that site's pages in it. Everything else of the hold (routing, the memory pass, artifacts, share links) treats it as held, as it should.
