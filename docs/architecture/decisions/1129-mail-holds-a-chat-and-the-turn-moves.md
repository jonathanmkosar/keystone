# 1129. Mail holds a chat, and the turn moves

Date: 2026-12-31
Status: accepted
Item: P22-18

## Context

The brief treats mail as sensitive: only a local or trusted model reads it. An ordinary chat did not. A chat on a hosted model could search the person's mail and be sent it whole.

`SPEC-version-five.md` left this to the owner, with a setting per person, on, as the recommended answer. He agreed on December 31, 2026.

## Decision

A tool that reads mail holds the chat before it runs, as a page from a sensitive space does. Everything that rests on a held chat then holds for mail: its route, its recap, its memory, its links.

The turn is not stopped. When its own model may not read what the chat now holds, the next step goes to a private model, and the chat stays there. Money chose otherwise (decision 1105): there the tool is not offered to a hosted model at all. Mail is asked for far more often, and a person should not have to know which model to pick first.

The private model is the first of the person's fallbacks, their default and their memory model that may read it, uses tools and is allowed them; then the one with the largest window. With none, the mail is not read, and the model says why.

Which tools read mail is a list in a setting, so that a mail connector of the person's own can be added to it.

## Consequences

- A person with only hosted models cannot read mail in a chat until they trust one, add a local one or turn the setting off.
- The model that asked for the mail wrote the search. Its words are in the call, and the mail is not.
- A sub-agent that read mail keeps its result in its own chat when the chat that sent it is on a hosted model.
- Mail pasted or attached by hand is not seen as mail.
