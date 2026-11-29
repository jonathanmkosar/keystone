# 0781. The reserve is held back from everyone, and a call is counted as it is let through

November 28, 2026 · decided in P7-10

## The question

"A setting holds a reserve back, so one person cannot spend the last of a day's calls" (`SPEC-connectors-and-weather.md`, Part 1), and for weather "stopping at `weather.reserve_percent` short of each". Is the reserve held back from everyone, or from people who already used their share? And is a call counted when it is let through, or when it is answered?

## The decision

- **From everyone.** A window is spent when its count reaches the limit less `connectors.reserve_percent` of it (at least one call), whoever made the calls. Calls stop there for the whole install until the window ends.
- **Counted as it is let through**, in every window and for its person, under the ledger's lock. A call that then fails was still counted.
- `connectors.reserve_percent` is an install setting, 20 by default, from 0 to 90.

## Why

- **One reading for both parts of the spec.** Weather's words say plainly that counting stops short of each limit; reading the connectors' line the same way keeps one rule.
- **Simple and safe.** A share for each person would need to know who is active; holding the reserve from everyone means no one, however busy, spends the last calls, and the service's own count, which may run ahead of Keystone's (a call counted there and lost here), is not reached.
- **Counting at the door** stops two calls made at the same moment from passing a limit together, and the service most likely counted a call that failed.

## What it costs

- A fifth of each limit is never used by default. The admin can lower the reserve, to nothing.
- If the owner meant a fair share for each person, the reserve would become "open only to people under their share"; the ledger already keeps each person's calls this month, so it is a small change.