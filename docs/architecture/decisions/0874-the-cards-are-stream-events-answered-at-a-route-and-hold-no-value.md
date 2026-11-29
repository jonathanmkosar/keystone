# 0874. The cards are stream events answered at a route of the turn, and hold no value

November 28, 2026 · decided in P10-10

## The question

How does a tool running in a turn show the person a card in the chat, take a password from it without the model or the record seeing it, and not hold up a run nobody follows?

## The decision

- As get_location's request does (P10-08): `browser_sign_in` asks through an `Asker` the turn puts on the call's context (`browser.WithAsker`, one added line in `runPlanned`). The card is a **`signin_request` stream event** (card, site, site id, whether the site refused the last answer, how long it waits, status), sent pending and again when it ends. It **never holds a user name, a password or a code**.
- The person's page answers at **`POST /api/v1/chats/{id}/turns/{turn}/signin`**. The route saves the values in the vault when Remember is on (decision 0872), hands them to the waiting call **in memory**, and replies with the card's new status. The API's log line and audit entry hold the method, the path and the status, never a body. A refused card's user name comes back to the person's own page from `GET …/signin/{request}` while the card waits, never in an event.
- The call waits **outside the person's browser lock**, so the sign-in view can open while a check card waits, and each card waits `agents.browser_signin_wait` at most (10 minutes as shipped), then ends the call: "nobody answered the sign-in card".
- **No page, no wait**: a turn no page reads (a scheduled run, a background task, a sub-agent) cannot ask. It signs in by itself with a saved password; with none, or when a code or a check is asked for, it ends at once with "Signing in to yahoo.com needs you: open a chat and ask again".
- The cards are drawn under the reply, as the approval cards are (`web/app/src/SignInCards.tsx`): real inputs, `autocomplete="username"` and `"current-password"` so a phone's keyboard and a password manager fill them, `"one-time-code"` with a numeric keyboard for the code, 16px so a phone does not zoom; the inputs are emptied as soon as the answer is sent.

## Why

- A password typed in a message would go to the model provider and stay in the chat history and the audit log for good (fixed rule 4). A card answered at a route of its own reaches only the vault and the waiting call.
- The pattern was already proven by get_location, with its readers count and in-memory hand-over.

## What it costs

- A card that waits ends with the server: a restart drops it and the call fails, and the person asks again.
