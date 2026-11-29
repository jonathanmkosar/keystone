# 0871. browser_sign_in is approved by the person on the card or by Remember, and Ask first makes it ask

November 28, 2026 · decided in P10-10

## The question

Signing in sends a form: a side effect outside Keystone, under fixed rule 2. By the time the agent signs in it has always read the site's page, so a tool that changes something would ask every time (the rule that content read never grants approval). The spec wants no card at all once a password is saved ("Sign in by itself", default policy `always`), and Ask first for a site to make the tool ask "as any tool under ask does". How does the tool sit in the approval policy without weakening the rule?

## The decision

- `browser_sign_in` is **read-only to the approval policy** (`ReadOnly: true`), so its default policy is `always` and the turn's outside-content rule does not ask for it. It is not `Inside`: its result is a page, outside content.
- Its side effect is approved by the person **inside the tool**, never by the model or a page:
  - with no password saved, nothing is sent until the person answers the sign-in card with their own values (their answer is the approval, as an approval card's is);
  - with a password saved, **Remember for the agent**, which the person ticked on that site's card, is their standing approval to sign in to that site, and nowhere else;
  - what is sent is fixed by the person: their own values, typed only on a page of the site they saved them for, read from the browser's own address at the moment of typing (decision 0873). The model chooses only that the browser signs in, and to which saved site, and only when the page is already on it.
- **Ask first** (a site's `signin` column, `ask`, set in Signed-in sites) makes the call's policy `ask` in `approveStep`, by one added line asking `browser.SignInAsks`: the approval card asks "Sign in to yahoo.com in the agent's browser, with the user name and password you saved for it.", why "you set yahoo.com to ask first", and declined the tool does not run. A tool policy of `never` for `browser_sign_in` still refuses it, and `ask` still asks for every site.
- Every click and typing of the agent on the signed-in site afterwards asks under every policy (decision 0853), unchanged.

## Why

- The outside-content rule exists so that a page cannot make the agent act. Here a page that tricks the model into calling the tool gets a sign-in to a site the person saved, on that site's own page, and nothing more: no value it can see or steer, no other host, and every click there still asks. The person's approval is real and their own: their card, or their Remember for that one site.
- Changing `approval.Decide` to let one non-read-only tool past the outside rule would loosen a check of a fixed rule, which no item may do. Making the tool's own gate the person's answer keeps the package and its checks as they are.

## What it costs

- A model misled by a page can sign the agent's browser in to a saved site without a card. The browser is then signed in, and every click and typing there asks; nothing else follows from it. A person who wants a card each time sets the site to Ask first.
