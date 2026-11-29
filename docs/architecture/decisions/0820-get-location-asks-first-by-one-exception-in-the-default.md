# 0820. get_location asks first, by one exception in the default policy

November 28, 2026 · decided in P10-08

## The question

The owner wants the agent to read his position when it needs it, after one approval for the account. `get_location` only reads, and a tool that only reads has the default policy `always` (`approval.Default`), so it would run with no question at all. How does a new person get asked once, without weakening the rule for any other tool?

## The decision

- **`approval.DefaultFor(tool, readOnly)`** is `approval.Default` with one exception: a tool named in the package's `askFirst` set, `get_location` alone, asks until the person sets a policy. `Decide` uses it for a call with no stored policy, and `policyRows` (`GET /api/v1/tools`) gives it as the tool's `default`.
- `approval.Default(readOnly)` is unchanged, with its test, and so is every other tool's default.
- The set is unexported data in the package, so no setting and no other package can empty it; the package still imports nothing of Keystone's.
- A person who answers the card with "Allow for my account", or chooses Allowed in Settings, stores `always`; Off stores `never`.

## Why

- The rule's package is fixed rule 2's guard. An exception that only makes a call ask, never run, keeps it stricter and never weaker; the `fixed rules` check still holds it to no imports.
- A flag on the tool (`AsksFirst`) would put the decision in the hands of whoever registers a tool. A name in the rule's own package keeps who asks first in the one place that decides.
- `get_location` stays `ReadOnly`: it changes nothing, so outside content does not make it ask, and an approval for it is never needed by `tools.Run`. What asks is the policy, as for any tool set to `ask`.

## What it costs

- The agents lane's package names one tool of the chats lane. A second such tool is one more line in `askFirst`.
- The card's reason needed its own sentence: the shared one says a tool that changes something asks, which `get_location` does not. `whyAsk` in `getlocation.go` gives it, and `approveStep`'s one line calls it.
