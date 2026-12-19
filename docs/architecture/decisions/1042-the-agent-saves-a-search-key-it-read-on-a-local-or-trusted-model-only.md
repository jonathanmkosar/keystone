# 1042. The agent saves a search key it read, on a local or trusted model only

December 19, 2026 · decided in P10-24

## The question

The owner wants his agent to sign in to a search service, fetch his key and set search up. It can sign in (P10-10) and read the page. Nothing let it store what it read. Should a key ever pass through the model?

## The decision

**Yes, through a model that is local or trusted, and no other.** `save_search_key` takes the key as its argument and stores it in the person's vault. In a chat whose turn runs on a hosted model the tool saves nothing and says why. Every model is offered the same tools, as before: the rule is in the tool, where the load test's fast path and the turn runner need know nothing of it.

**It asks, as any tool that changes something.** The card shows the kind and the last four characters.

**The password still goes on the sign-in card.** The model never sees it.

## Why

- The owner said it plainly: this is what the system was built for, and the model is his own, on his own computer.
- A key the model read on a page is already in the chat. A tool that stores it adds nowhere new for it to be.
- A key and a password are not alike. A key can be revoked and made again in a minute; the card for a password is already built and costs one answer, once.

## What it costs

- **The key is in that chat's record,** in the tool call's input, as fixed rule 4 requires of every call. It is encrypted at rest with the rest of the person's data, and a debug file takes keys out.
- **A person with only hosted models cannot use it.** They paste the key in Settings.
- **Search keys only.** A model provider's key, or any other secret, has no such tool.
