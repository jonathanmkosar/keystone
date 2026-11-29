# 0890. What of decisions 0580 to 0585 and 0850 to 0855 still holds, and why approval.Decide is unchanged

November 29, 2026 · decided in P10-11

## The question

P10-03 made every click and typing in the agent's browser a side effect, so each asked once the chat had read a page (decisions 0580 to 0585). P10-09 made every click and typing on a signed-in site ask under every policy (decisions 0850 to 0855). The owner saw a card for typing a city into a public flight search and asked for less: ask for sensitive data, buying, booking, sending, posting and deleting, and browse everything else (`docs/plan/SPEC-ask-when-it-matters.md`). Which parts of those decisions still hold, and does the approval rule change?

## The decision

- **`approval.Decide`, `Check`, `CheckCall`, `CheckReach` and the fixed rules check are unchanged.** A side effect still asks once the turn has read outside content, a call that reaches other people still asks under every policy, and a call on a signed-in site that acts there still asks under every policy. What changes is which browser calls are side effects: a single call that only browses goes to `Decide` as one that reads (decision 0891).
- **0580 (the pipe) holds** unchanged.
- **0581 (every request is decided, and a page sends only on an approved click) holds**, with a browsing call in place of an approved click: while a browsing call acts the page may send as during an approved one, but never to a signed-in site (decision 0893). A page that sends as it loads or in the background still sends nothing.
- **0582 (one browser a person, a fresh profile) holds** unchanged.
- **0583 (a click names its element, and only its label is touched) holds** unchanged, and is the first of the tool's own looks: the model's label must match the element, and the element must still browse (decision 0892).
- **0584 (screenshots) and 0585 (off until each person switches it on) hold** unchanged.
- **0850 (what of 0580 to 0585 still holds) holds**, read with this record.
- **0851, 0852, 0854 and 0855 hold** unchanged.
- **0853 (every click and typing on a signed-in site asks under every policy) is narrowed**: on a signed-in site a plain link, a tab or a menu that sends no form, and typing into a search field browse; every other click and typing there asks under every policy, whatever its words, and so does an element Keystone cannot read. A browsing call there sends nothing to the site (decision 0893).
- **`guard.SideEffect` is unchanged**: clicking and typing are still side effects as actions, the tools are still not read-only, and `browser_test.go` and verify still tie the flag to it. One call is judged on its own.
- **`browser_type` still refuses** every password, one-time-code, payment and sign-in field, and `browser_click` every sign-in button and file chooser (P10-10's rules hold).

## Why

- The fixed rule is about side effects outside Keystone, and content the agent read never granting approval. Following a link, picking a date or typing a place into a search changes nothing outside Keystone that a person would need to approve; buying, sending, deleting and typing personal data do. Moving the line between the two, from the tool to the call, keeps the rule whole and asks where it matters.
- The line is drawn by Keystone from the page as the browser reads it, never by the model or by the page's words about itself, and it is checked a second time where the call runs, so a page that changes after the turn decided cannot slip a buy through as a search.
- `Decide` takes `ReadOnly` as an argument already; giving it the call's truth rather than the tool's needs no change to the rule or to its checks, which a fixed rule's check forbids loosening.

## What it costs

- A mislabeled button on a site that is not signed in, whose words are not on the list and whose form asks for no personal data, runs without asking. The browser holds no sign-in there and the guard refuses every payment field, so it can spend nothing and act as nobody; the spec accepts this.
- Approval cards for browser calls no longer name the content the chat read; they say what the call does instead (decision 0891).
