# 1046. A password the person wrote in the chat is typed, for the site they named, on a local or trusted model

December 19, 2026 · decided in P10-27

## The question

The owner gave his agent an email and a password and asked it to sign in. At the site's sign-in page it stopped. He wrote: "It shouldn't stop me from doing that, but you, the agent, should do that. Agent should put the password in. Agent should put the email in."

Keystone read the page correctly: a look at the real page, with nothing typed, found the field, took it as a user name field and raised the sign-in card. The stop was the design. `browser_sign_in` took a site and nothing else, so what he had already written could go nowhere but onto a card, typed a second time. Should the tool take a user name and a password from the chat, and on what conditions?

## The decision

**`browser_sign_in` takes `username` and `password`.** Keystone types them, by the rules it types a saved sign-in by: only on the named site's own pages, read from the browser as it types, and only into fields of the right kind. `browser_type` still refuses every password, sign-in and code field.

**It takes them only when both hold:**

- **The chat's model is local or trusted.** The password passes through it. This is decision 1042's rule for a key.
- **The person themselves wrote that password in this chat, word for word, and named the site**: its domain, or its name as a whole word of four letters or more ("google" for `google.com`). Only their own messages are read, never a tool's result and never the model's text.

**Short of either, nothing the call carried is typed** and the sign-in card asks, filled with the user name. The result says why in one sentence.

**A sign-in made this way is saved in the person's vault once the site has taken it,** as the card's Remember saves one. The next sign-in to that site needs nothing from the chat and no card.

**No approval card is added.** The person's own message, holding the password and the site, is the approval.

## Why

- He had already done the one thing the card exists to get: given the password, himself, for that site. Asking again was the "approval card never ending" he named.
- The second condition is what keeps fixed rule 2. A page can tell the agent to sign in somewhere and can even print a password. It cannot put that password and that site's name into the person's own messages. `personSaid` reads nothing else.
- The site check is the look-alike check the card made by naming the site. A password he gave for one site is not typed on another: the site must be in his words, and the guard types only on pages under it.
- Saving it is what makes the second sign-in quiet, and it is what he asked for: "I'm willing to save a password".

## What it costs

- **The password is where the chat is.** He wrote it in a message, so it is in the chat's record, in the model call's audit entry and now in the tool call's input and its audit entry, all in his own folder and sealed with his keys. Until now a password was in none of them. "What is kept" in `browser-use.md` says so. The sign-in card remains the way that keeps a password out of the chat.
- **A hosted model gets the card,** however the person asked.
- **A site named by a short or common word is not matched by its word.** Its domain in the message always is.
- **A password of fewer than six characters is not taken** from the chat: it stands in too many sentences.

## What was not chosen

- **Letting `browser_type` type into password fields.** That is the guard every other protection of a sign-in rests on, and a check on fixed rule 2. It is unchanged.
- **Taking the values on the model's word.** A page could then have the agent type a password it read somewhere.
- **A card that confirms the site first.** It is the card he asked to be rid of, and his message already names the site.
- **Not saving the sign-in.** Every later sign-in would need the password in a chat again.

This amends decision [0871](0871-browser-sign-in-is-approved-by-the-person-on-the-card-or-by-remember.md): a sign-in is approved on the card, by Remember, or by the person's own message that gives the password for the site.
