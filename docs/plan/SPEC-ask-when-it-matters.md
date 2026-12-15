# Spec: ask only when it matters

Written from the owner's ask of November 29, 2026. A chat had been planning a trip for a while, and the agent opened a flight search and was about to type a city into its "Where from?" field. Keystone showed an approval card: "Asking because this chat read outside content, from browser_open." His words: "I think this is overkill. This is not a good experience. Sensitive stuff I can totally understand, low-confidence clarification stuff sure, but I'd rather err on streamlining and making common-sense decisions. Sensitive data, ask for approval; deleting and removing data, ask; otherwise everything else streamline as much as possible. I'd rather you come back and say this doesn't make sense, I need to ask you a clarifying question because I tried it and it didn't work out."

The item is P10-11. It changes P10-03 (browser use) and P10-09 (signed-in sites) in one way: **a browser call that only browses is reading, not a side effect.**

## What does not change

- Fixed rule 2: a side effect outside Keystone happens only under the approval policy, and content the agent read never grants approval. `approval.Decide`, `Check`, `CheckCall` and `CheckReach` are unchanged, and so is the fixed rules check.
- A side effect still asks once the turn has read outside content. What changes is which browser calls are side effects. Keystone decides that from the page as the browser reads it (the element's kind, its form, its link, its words), never from the model's input or from what the page says about itself.
- `browser_type` still refuses every password, one-time-code, payment and sign-in field. Signing in is P10-10's.
- A call that reaches other people asks, as P12-02 says.

## Browsing: runs without asking, even after outside content

**On a site the agent's browser is not signed in to:**

- following a link; clicking a tab, a menu, a filter, a sort, a date in a picker, "show more", a search button, or an option in a list;
- typing text that is not personal data (below) into a field the guard does not refuse: a search, a place, a date, a number of travellers;
- sending a form whose fields hold only such text and whose button's words are not on the ask list.

**On a signed-in site:** only what cannot change the person's account there:

- following a link: an anchor whose address the browser opens, with no form behind it;
- a tab or a menu that sends no form;
- typing into a search field (`type=search`, `role=searchbox`, or a field of a form whose method is GET).

## Still asks

- **Buying, paying, booking, ordering, subscribing, signing up, applying, sending, posting, publishing, deleting, removing, cancelling, unsubscribing:** a button or link whose own words (its text, label, value or title) match the words in `agents.browser_ask_words`.
- **Personal data typed anywhere:** an email address, a phone number, a street address, a date of birth, a card, account or identity number, or the person's own name from their profile. A form that also holds a field asking for one of these asks when it is sent.
- **On a signed-in site:** every button that sends a form or is not a plain link, and every typing outside a search field, whatever its words. A page can label a button "Search"; on a signed-in site the structure decides, not the words. So the roster change still asks, as the owner said.
- **An element Keystone cannot read** asks on a signed-in site. On a site that is not signed in it browses unless its words are on the ask list. The browser there holds no sign-in and the guard refuses every payment field, so a mislabeled button can spend nothing and can act as nobody.

The card says why it asks in plain words: "This books something.", "This deletes something.", "This types your email address.", "This changes your account on example.com, where the agent is signed in as you." It no longer says "this chat read outside content" for a browser call.

## When it doesn't work, the agent asks a question

The agent's instructions gain one paragraph. When a step fails twice, or the agent cannot tell what the person wants (which of two airports, which dates), it stops and asks the person a plain question in the chat. It does not keep trying, and it does not show an approval card for something it is unsure of. The question ends the turn, and the person's answer goes on with the task.

## Settings

| Key | Default | Scope | Meaning |
| --- | --- | --- | --- |
| `agents.browser_browse_free` | on | person | Browsing runs without asking, even after outside content. Off: every click and typing asks after outside content, as before P10-11. |
| `agents.browser_ask_words` | buy, purchase, pay, checkout, place order, book, reserve, subscribe, sign up, register, send, post, publish, submit, delete, remove, drop, cancel, unsubscribe, trade, transfer | install | The words of a button or link that make a click ask. Matched as whole words, ignoring case. "Apply" and "confirm" were dropped on merge (November 29, 2026): date pickers and dialogs use them, and a real booking or payment still asks by its other words. |

## Proof

On stand-in pages on this machine, with the fake model and the real browser where it is installed:

- A chat reads a page, then types a city into a search field, picks a date and presses Search: no card, and every call is still in the audit log.
- "Book", "Buy", "Delete" and "Send" buttons ask. So does a link whose words say "Remove".
- Typing an invented email address, an invented phone number or the person's profile name asks, and so does sending a contact form that holds an email field.
- On a signed-in stand-in site, a link and a search field run. A button labeled "Search" that sends a POST form asks. A roster-style "Add" asks.
- With `agents.browser_browse_free` off, every click and typing asks after outside content, as before.
- The fake model's step fails twice and the turn ends with a question to the person, not an approval card.
- The approval check in `verify` gains these cases, and fails if a buy, delete, send or personal-data call ever runs without an answer after outside content. The fixed rules check is unchanged.

## Questions, with the recommended answers (assumed until the owner says otherwise)

1. **Reversible additions in his own accounts outside the browser** (a calendar event with no guests, a Gmail draft or label) after outside content: should they stop asking too? Recommended: yes, as a follow-up item on the same principle. Deleting and sending still ask, and this item covers only the browser.
2. **Is the person's own name personal data?** Recommended: yes. Typing it asks, since a booking form needs it, and a booking asks anyway.

## Owner gate

The live check: in a chat he asks for flights, and the agent fills the search with no card. A booking, if he goes that far, asks.
