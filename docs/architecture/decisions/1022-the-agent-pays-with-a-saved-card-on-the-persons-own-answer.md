# 1022. The agent pays with a saved card, on the person's own answer to each payment

December 6, 2026 · decided by the owner

## The question

The owner asked an agent to buy aquarium tickets, and it stopped at the card form: the browser never typed into a payment field and never pressed a pay button (P10-03, P10-10). He asked for a way through: "If I approve the actions then it can carry it out. That is what I want to happen." He asked whether a password manager such as LastPass could hold the card.

The rule that stopped it was a choice made for browser use, not one of the four fixed rules. Fixed rule 2 says a side effect outside Keystone happens only under the approval policy and that content the agent read never grants approval; a payment the person approves themselves fits it.

## The decision

- **A card is saved in the person's own vault** (P2-03), sealed, one entry a card (`card.<id>`): number, expiry, security code, and, when given, the name on the card and the billing postal code. The person types it once in Settings, General, Browser use, Saved cards. No route gives a number or a code back; a card is listed, and named to the model, by its label, "Visa ending 4242".
- **A new tool, `browser_pay`**, takes the site, the total as the page shows it, what is bought and which card. It reaches other people (it spends the person's money), so it always asks, whatever the person's policy, and runs only on the person's own answer to that call (`approval.CheckReach`): a standing policy never covers it and content the agent read never grants it. One approval is one payment: the approval covers that call's input alone and is marked used.
- **Keystone, never the model, types the card**: only on a page whose address, read from the browser itself as each value is typed, is under the approved site over https; only into the card form's own field for each value (`guard.CardFieldOf`, `guard.CheckPayFill`); and only when the page shows the approved total, checked before typing and again just before the press. Then it presses the form's own button once.
- **What it does not do**: type into a card form inside a payment company's frame, answer a bank's confirmation, or try again after a refusal. Each of those ends the tool with a line telling the agent to hand the page and the total to the person.
- **Not LastPass.** It has no interface for this short of its command-line tool, which needs the master password unlocked on this computer while the agent runs. Keystone's vault already holds the person's site passwords with the same "typed, never shown to a model" path.

## Why

- The person sees the site, the total, what is bought and the card on the approval card, and their click is the only thing that lets it run.
- Checking the total and the host from the browser itself means a page cannot spend more than was approved or move the card to another site.
- `browser_type` still refuses every payment field, so the model cannot type a card by itself.

## What it costs

- The approval card's "what is bought" comes from the model; the site and the total are checked against the page, but the item is not.
- The press is the form's first submit button, as a sign-in's is. A checkout whose card form's first button is not the pay button would be pressed wrongly; the total check and the result's next step (read the page, never pay again) are the guard.
- Many checkouts take the card in a payment company's frame. Those stay the person's to pay, as before.
