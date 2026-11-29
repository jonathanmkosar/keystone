# 0913. A provider for a person who is gone is listed so, and removed only by the admin

November 29, 2026 · decided in P7-08, on the owner's answer

## The question

One of the admin's providers may be for one person (P7-09). When that person is no longer on the install, what happens to the provider and its key in the install vault? (agents 019; the owner answered as recommended.)

## The decision

- **Nothing happens by itself.** The provider stays in `data/admin/search.db` and its key in the install vault. No search reaches it: a search tries only providers for the person searching (decision 0771).
- **The admin's list marks it `gone`**, with no person's name, and the admin's General screen lists it under "For people who are gone", with only a remove button. Its use this month still shows, as a person who is gone.
- **A change is refused** (400 `bad_provider`): who it is for must name a person of the install, so it cannot be switched or edited back into use by accident.
- **Removing it** removes the entry, its state and its key, as for any provider; its counts stay as a record. No person's log is written, since there is no person to write to; the admin's log has the call.

## Why

- Keys are never deleted silently: the admin may want to give the provider, and its paid key, to someone else, and removing it is one click when they do not.

## What it costs

- A gone person's provider can only be removed, not moved to another person; the admin adds a new one for the other person, with the key again.
