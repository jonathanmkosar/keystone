# 1106: One Google client for everyone, set by the admin

December 27, 2026. Amends 0350 and 0352, on where the OAuth client is kept.

## The question

Gmail and Calendar needed the client's id in a setting and its secret in a vault, for each person, from a terminal. How does a new person connect Google without that?

## The choice

**One client for the install, set once on Admin → Google.** Its id, secret and return address are one entry of the install vault, so they never go out of step. Each person then presses Connect Google and signs in to their own account.

**A person's own client goes first, whole or not at all.** Their id is never used with the install's secret.

**The secret is written and never read back**, and a refusal never repeats what was typed, as with every key the admin stores.

**The return address is fixed by the admin.** Google takes only addresses registered on the client, and the phone app has no page of its own to take one from.

**A sign-in the phone app starts ends in the app.** The page Google sends the browser back to passes the state and the code on to `keystone://google`, by the mark the server put in the state. The page needs nobody signed in, and it passes on nothing else.

## What it costs

- Taking the client away, or changing it, ends every sign-in made with it.
- The admin's Google project is what Google shows each person on the consent page, with its warning while the client is not verified.
- Another app on the phone could claim `keystone://`. It would get a code it cannot use: the verifier stays on the server and the state belongs to one person's session.
