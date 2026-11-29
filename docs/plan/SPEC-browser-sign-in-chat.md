# Spec: signing in from the chat

Written from the owner's ask of November 28, 2026, after trying P10-09's sign-in view: "I would like the agent to handle the user and password sign-in. No bad experience. I need a more streamlined experience. Just grab what you need, like user and password, and the system handles the rest. I want the experience in the agent chat." Asked how the password should be given, he chose **a card in the chat**, over typing it in a message (which would send it to the model provider and keep it in the chat history and the audit log for good, under fixed rule 4).

The item is P10-10. It builds on P10-09 (`docs/plan/SPEC-browser-sign-in.md`), which it changes in one way: **Keystone itself may now type a person's saved password into a sign-in form**, on a page of the site the password was saved for. The model still never sees, types or holds a password, and `browser_type` still refuses a password, one-time-code or payment field. P10-09's sign-in view stays, as the fallback for a bot check.

## The flow in the chat

1. The person asks for something on a site, such as "check my fantasy team and pick up a kicker". No setting is needed first.
2. The agent opens the site. When a page asks it to sign in, it calls **`browser_sign_in`** with the site.
3. **No password saved for the site:** the turn shows a **sign-in card** in the chat, in place of the tool's result, and waits:
   - "Sign in to yahoo.com", a username field, a password field, **Remember for the agent** (on), **Sign in** and **Not now**.
   - The card's fields are the page's own inputs (a password field with autocomplete set for a password manager), so a phone's keyboard and a password manager both work.
   - **Sign in** posts the two values to Keystone's own route, never into the chat: they are saved in the person's vault (P2-03, sealed) under the site, the site is added to Signed-in sites if it is not there, and the tool goes on. **Not now** ends the tool with "The person chose not to sign in."
4. **A password saved:** no card. Keystone signs in by itself (below).
5. **Keystone signs in**: it finds the username or email field and the password field on the page, by the guard's own reading of a field (`guard.Kind`), types the saved values into them over the devtools pipe, and presses the form's button. A site that asks for the username on one page and the password on the next is followed, page by page, up to `agents.browser_signin_steps` pages.
6. **The site asks for more:**
   - **A code** (a one-time-code field, or a page that says a code was sent): the chat shows a **code card** with one field. Keystone types the code; it is kept nowhere.
   - **A bot check or anything Keystone cannot read** (a CAPTCHA, a picture puzzle, a passkey, a page with no field it knows): the chat shows a card, "yahoo.com wants to check it's you", with **Open the sign-in view**, which opens P10-09's view over the chat. Done there goes on with the turn. The agent never solves a bot check.
7. **Signed in**: the cookies are kept as P10-09 keeps them, and the tool's result says "Signed in to yahoo.com as j…@…" (the username cut, the password never). The agent goes on with the task. Its clicks and typing on the signed-in site still ask, as P10-09 says.
8. **The password is refused by the site**: the card comes back, saying the site refused it, with the username filled in.

A run with no page open (a schedule, a background task, a sub-agent) signs in by itself with a saved password; with none, or when a code or a check is asked for, the tool ends with "Signing in to yahoo.com needs you: open a chat and ask again", and nothing waits.

## Where a password may be typed

- **Only on a page under the site it was saved for**, read from the browser's own address for the page at the moment of typing, never from the page's words or the model's input. A page of another site that looks like Yahoo's sign-in gets nothing (fixed rule 2's spirit: content the agent read never chooses where a secret goes).
- Only into a field the guard reads as a password field, and the username only into a username, email or text field of the same form.
- Only over `https`.
- Never by `browser_type`, and never in a tool's input or result.

## The approval

- `browser_sign_in` with the card is approved by the person's own **Sign in** on the card.
- With a saved password, its default policy is `always`: **Remember for the agent** is the person's standing approval to sign in to that site. Signed-in sites gives each site **Sign in by itself** (on) or **Ask first**; Ask first makes the tool ask, as any tool under `ask` does (a decision record).
- Clicking and typing on the signed-in site afterwards ask under every policy, unchanged from P10-09.

## What is kept, and what is never written

- The username and password: in the person's vault, sealed, one entry a site (`site.<domain>`), read only by the code that types them. **Forget** removes them with the cookies; Signed-in sites gains **Change password** and **Remove password**.
- Never in a model call, a chat message, a stream event, the server's log, a tool's input or result, or the audit log. The card's route writes one audit entry, "saved a password for yahoo.com", with no value. A code is kept nowhere.
- `verify` fails if a saved password or a code typed in a card reaches any model call, message, stream event, log or audit entry, or a plain file, or if a password is typed on a page of another site.

## Settings

| Key | Default | Scope | Meaning |
| --- | --- | --- | --- |
| `agents.browser_signin_steps` | 4 | install | The most pages Keystone follows to sign in (username page, password page, and so on). |
| `agents.browser_signin_wait` | 10m | install | How long the sign-in card or the code card waits for the person before the tool ends. |

## Proof

On stand-in sites on this machine (a two-page sign-in with a username page and a password page, a one-page sign-in, a page asking for a code, a page with a bot check, and a look-alike sign-in page on another host), with the fake model and the real browser where installed:

- A chat asks for a page behind the sign-in; the agent calls `browser_sign_in`; the card appears; Sign in saves the password and signs in through both pages; the page behind the sign-in is read; no model call, message, event, log or audit entry holds the password.
- A second chat signs in by itself, with no card.
- The code page shows the code card; the code is typed and kept nowhere.
- The bot-check page shows the card that opens the sign-in view, and the agent does not touch the check.
- A refused password brings the card back with the username filled in.
- The look-alike page on another host gets neither the username nor the password, and the tool says why.
- Ask first makes the tool ask; Not now ends it with nothing saved.
- A scheduled run signs in by itself with a saved password, and with none ends without waiting.
- Forget removes the password and the cookies; another person never gets either (fixed rule 1).

## Owner gate

The live check: he asks in a chat for his Yahoo league's news, signs in through the card, and approves one roster change. Yahoo may ask for a code (the code card) or a bot check (the sign-in view) each time; the live check says which.

## Not in this item

- Reading passwords from the person's own browsers or password manager: never. A password manager may fill the card, on the person's own device.
- Passkeys: the agent's browser has none; a site that insists on one goes to the sign-in view and stays unsupported.
