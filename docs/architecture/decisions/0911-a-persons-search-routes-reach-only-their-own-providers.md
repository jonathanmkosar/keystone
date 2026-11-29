# 0911. A person's search routes reach only their own providers, and say only whether a key is stored

November 29, 2026 · decided in P7-08

## The question

The spec gives each person "only the providers they added" to manage, and no route may return a key. What do a person's routes (`/api/v1/web-search`) do with a name of the admin's, and what do they say about a key?

## The decision

- **The routes open the person's own set only** (`web.Own`). A change or removal of a name that is not in it, the admin's or another person's, is 404 `not_found`, the same answer as a name that is nowhere: a person cannot tell from the answer what the admin set for someone else. Adding a name the admin or another person already uses is 409 `exists`, as P7-09 settled.
- **A reply's provider is a type of its own, `web.Row`**, built field by field. It has no key and no key name, only `takes_key` and `key_set`. The admin's providers a person gets are `web.Offer`, by name only (decision 0774).
- **A key goes one way.** It is sent in the body that stores it (`key` in `POST` or `PUT`), written to the person's vault as `search.<name>`, and never returned or logged; the API shell does not record bodies.
- **The move of `provider.tavily` runs first**, as a search runs it, so a person who has only the old key sees it as their provider `tavily` before their first search.

## Why

- A key name says how a vault is laid out, and the moved Tavily provider's key name is not `search.<name>`; nothing on the screen needs it.
- A 404 for anything that is not theirs is the simplest answer that names nothing.

## What it costs

- A person who types the name of the admin's provider into the address bar of the API is told only that they have none by that name.
