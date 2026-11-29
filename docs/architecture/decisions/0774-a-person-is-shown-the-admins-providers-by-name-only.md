# 0774. A person is shown the admin's providers by name only

November 28, 2026 · decided in P7-09

## The question

A person's Settings → Web search lists, below their own, "the admin's providers they get, by name only", and their Operations shows the state, quota left, next reset or test and searches this month of every provider they use (`SPEC-web-search.md`, "Records and screens"). What exactly may a person be given about one of the admin's providers?

## The decision

`web.Offered(ctx, store, install)` returns a `web.Offer` for each of the admin's enabled providers the person gets, those for them first and then the general ones, in the order a search tries them:

| Field | |
| --- | --- |
| `name` | The provider's name, which a result's last line already shows them. |
| `group` | `person`, for them alone, or `general`. |
| `state` | `ready`, `cooling`, `out`, `failing` or `refused`. |
| `until` | When it comes back, when that is known. |
| `left` | What is left of its quota, when known. |
| `searches` | Their own searches of it this month. |

Nothing else: no kind, endpoint, key name, whether a key is stored, cost, why words or total searches. It is a type of its own, not the admin's `View` with fields blanked, so a field added to `View` later never reaches a person by default.

## Why

- **A person never sees the key of any of the admin's providers** (P7-09's proof), and should not learn where the admin's providers live: an endpoint can be the admin's SearXNG on the home network, and a key name says how the admin's vault is laid out.
- **A separate type fails safe.** The admin's view grows with P7-08; the person's does not grow unless someone adds a field to `Offer` on purpose.

## What it costs

- A person cannot tell which service a general provider is. The name is the admin's to choose, and can say so.
