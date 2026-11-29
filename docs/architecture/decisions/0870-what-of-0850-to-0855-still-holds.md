# 0870. What of decisions 0850 to 0855 still holds

November 28, 2026 · decided in P10-10

## The question

P10-09 let the agent's browser keep a sign-in the person made themselves, in a view of the browser (decisions 0850 to 0855). The owner found the view a bad experience for his main use, and asked that the agent handle the user name and password from the chat (`docs/plan/SPEC-browser-sign-in-chat.md`). P10-10 lets Keystone type a password the person saved. Which parts of the six decisions still hold?

## The decision

- **0850 (what of 0580 to 0585 still holds) holds**, with one change to its reading of 0581 and 0582: the browser may now sign in, but only Keystone signs in, never the model, with the person's own values, on the site they saved them for (decisions 0871 and 0873). The pipe, the request rule (a page sends only while an approved action is under way; a sign-in's typing and its button are such an action, approved by the person), one browser a person, a fresh profile, the cookie check after each call: unchanged.
- **0851 (the person signs in in a view of the agent's browser) is changed**: the view is no longer the way in, it is the fallback. Signing in starts in the chat, with a card; the view opens over the chat only for what Keystone does not do (a bot check, a passkey, a page it cannot read), at the page of the check (decision 0875). Add a site and Sign in again in Signed-in sites still open it.
- **0852 (a site's cookies are sealed with the files key, one file a site) holds** unchanged. A sign-in from the chat keeps its cookies the same way, in the same file.
- **0853 (every click and typing on a signed-in site asks under every policy) holds** unchanged. browser_sign_in is not a click or a typing of the model's: it never takes text from the model, and its own approval is the person's (decision 0871). Every click and typing of the agent on the site afterwards asks, as before.
- **0854 (a sensitive site holds the chat) holds** unchanged: a sign-in that ends on a sensitive site holds the chat as a read there does.
- **0855 (scheduled runs read signed-in sites while their switch is on) holds**, and reaches the sign-in: a scheduled run or a background task signs in by itself with a saved password while `agents.browser_sites_unattended` is on; with none saved, or a code or a check asked for, it ends at once, never waiting (decision 0874).
- **What P10-09 said the browser never does, it still never does through the model**: `browser_type` refuses every password, one-time-code and sign-in field, `browser_click` never presses a sign-in form's button, and the agent never solves a bot check. The sign-in view's words ("Keystone never sees or keeps your password") are changed in Signed-in sites to say a password is kept only when the person saves one.

## Why

- The owner's ask is one thing: that he gives the user name and password once, in the chat, and the rest is automatic. Every part of 0850 to 0855 that keeps the agent from acting by itself still holds; only the view's place changes, and Keystone's own code (never the model) gains the right to type a value the person gave it, under rules a page cannot steer.

## What it costs

- A password saved for a site is in the person's vault, where their provider keys are: sealed by the same data key (P2-03), never in plain text on disk. A person who wants none kept turns Remember off, and the password is used once and held only in memory for that call.
