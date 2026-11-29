# 0853. Every click and typing on a signed-in site asks under every policy, and runs only if decided for that site

November 28, 2026 · decided in P10-09

## The question

A signed-in browser acts as the person on the site. How is it made sure that every click and every typing there asks the person, under every policy, including `always` and in a chat that has read nothing?

## The decision

- **A small, separate change to the approval decision** (`internal/tools/approval`, lines added only): `approval.Call.SignedIn`, "the call clicks or types on a site where the agent's browser holds the person's own sign-in", and `ReasonSignedIn` (`signed_in`). `Decide` asks for such a call whatever its policy, after `never` (which still refuses) and after a call that reaches other people (which keeps its own reason). The package still imports nothing of Keystone's.
- **The turn asks the browser.** `approveStep` calls `browser.SiteForCall` for each call of `browser_click` or `browser_type`: the listed site the person's tab for this chat shows now, read over the pipe, or "". It passes `SignedIn` to `Decide`, and when the call asks for that reason it puts the site on the card: "Click “Add” (element 7) on yahoo.com, signed in as you." and "Asking because the agent's browser is signed in to yahoo.com as you, so every click and every typing there asks, whatever you have set." (`Runner.signedInCard`, the only lines of `approvals.go` changed besides the call to `Decide`).
- **A second guard, in the tool.** `SiteForCall` notes the site each call was decided for. When the call runs, its page's site is read again; a click or a typing on a listed site that was not decided for that site (the page moved after the turn asked, or a caller that did not ask) is refused: "the page is on yahoo.com now … this call was not asked about as one there, so it was not made".
- **A listed site asks whether or not it is signed in yet**; a result says "Signed in to … as you." only for a site the person signed in to through the view.
- **Unchanged**: no typing into a password, payment, one-time-code or sign-in field, no pressing a button of a form that holds a password, no bot check. On a signed-in site such a refusal, and a page that lists such a field, tell the model to ask the person to sign in again.

## Why

- A click on a signed-in page almost always asks already, because the chat has read the page (outside content). The spec asks for it to ask even where that mark is missing, and for the card to say that the agent acts as the person there; the rule belongs in the one place every call is decided.
- The decision is made before the call runs, and a page can move between the two. The tool's own check closes that gap without the turn and the tool sharing anything but the note.

## What it costs

- One read of the page per click or typing at the decision, while the person's browser is held, and one more when it runs.
- A note that is never taken (a call that was declined) stays in memory until the pool's map of 4096 notes is emptied.
