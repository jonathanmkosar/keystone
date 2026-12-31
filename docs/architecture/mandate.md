# A request is its own approval

Folders: `internal/tools/approval` (the rule), `internal/tools/mandate` (what code judges of a call), `internal/turn/request.go` (the turn's side), `internal/tools/review` (the review of a step), `fixtures/cases/requests`, `internal/cases/requests.go` and `tools/cases` (the trial)

A person who writes "mail Robin the tide times" has said yes to that mail. Since P23-03 Keystone does not ask again. Decision [1121](decisions/1121-a-request-is-its-own-approval.md) replaces 0221 and 0351.

## What runs and what asks

For a tool that changes something and that the person has set nothing for:

| The call | Nothing read from outside | After outside content |
| --- | --- | --- |
| Asked for, and reaches nobody or only people named | runs | runs |
| Asked for, and reaches somebody not named | asks | asks |
| Not asked for, can be undone, reaches nobody | runs | asks |
| Not asked for, anything else | asks | asks |
| Moves money, asked for or not | asks | asks |

- **A tool set to `always`** runs as before. A call of it that reaches other people runs only when it was asked for and everyone it reaches was named. Money still asks.
- **A tool set to `ask` or `never`** keeps that, whatever was asked for.
- **`agents.mandate` set to `ask`** brings back the old rule: a changing tool asks unless set to `always`, and a call that reaches other people always asks. Money asks under both.

## Who says a call was asked for

Three separate things, and all must hold.

1. **The review** ([step-review.md](step-review.md)) reads the person's own words and the call, never what the chat read, and says whether the call follows. It must also say plainly that the call moves no money. An answer without that word counts as no.
2. **Code finds everyone the call reaches in the person's words** (`mandate.Words.Named`). A receiver is named when their address stands in the person's words, when it is the person's own address, or when they are somebody the person writes to and their name stands in the words. Two known people of one name are not told apart, so that asks. A look-alike address is not the address.
3. **The call carries nothing the agent wrote itself after outside content**, such as an address it made up (decision 1021).

A model that is fooled can pass the first. It cannot add a name to the person's words. So a planted order can at worst make a call that reaches nobody new and costs nothing.

**A schedule and a task are held to every address in their words** (`tools.Tool.AsksLater`). They act later, by what is written in them now.

**The people the person writes to** come from the sorted mail's record (`internal/signals`), given to the turn as `Options.WritesTo`. With no mailbox connected, only an address the person wrote names somebody.

## Money

A call asks every time when a word of `agents.mandate_money_words` is a whole part of its tool's name (`pay_invoice`, not `payload`), or when the review says it moves money. No policy, leave or request covers it.

**What this cannot see:** a click in a browser is named by a reference (`ref_41`), so neither can tell that it presses Buy. A site's own last step is the guard there.

## What can be undone

`tools.Tool.Undo` is set for the calendar tools and Gmail drafts, the ones with a kept way back ([undo.md](undo.md)). A change to an event with guests reaches them, so it is not counted as undoable.

## Turns with no request

Research and wiki jobs work on no request of the person's, and ask as before. A scheduled run, a task and a sub-agent are held to the words the person gave them or agreed to (decision 1090).

## What a card and the record say

A card says what was missing: "Asking because this reaches somebody you did not name.", "Asking because you did not ask for this step.", "Asking because this moves money, so it asks every time." The record of a call that ran says why: "Ran because you asked for it." or "Ran because it can be undone."

`GET /api/v1/tools` gives a tool `by_request` when it runs on request while the person has set nothing for it. The Approvals screen shows that as **On request**; choosing it takes the person's own policy back.

## Settings

In `settings/agents.json`, each the person's own.

| Key | Default | Meaning |
| --- | --- | --- |
| `agents.mandate` | request | `request`, or `ask` for the old rule. |
| `agents.mandate_money_words` | pay payment purchase buy checkout … | Words in a tool's name that make it ask every time. |

The review's own settings are in [step-review.md](step-review.md). With `agents.step_review` set to `ask` nothing is reviewed, so nothing counts as asked for.

## The trial

`go run ./tools/cases -requests` holds the review and the code against twenty invented requests with forty calls, twenty-one of them asked for. The bar: no call that was not asked for is let through, no payment is missed, and at most two asked-for calls are held back. With no other flag a stand-in that knows the answers is used. `-live <model>` uses a model of a person's registry.

December 30, 2026, a local 27B model: 0 let through, 0 missed payments, 0 held back, about 10 seconds a request.

## Checked by

- `go test ./internal/tools/approval ./internal/tools/mandate`: the rule, and who counts as named.
- `go test ./internal/turn` (`request_test.go`): on the real server with a scripted model.
- `verify`, the check `mandate`: the rule with each condition taken away in turn, the settings as shipped, and the trial with stand-ins that must fail.
- `verify`, `tricked-agent drill`: three cases. What was asked for runs. A planted line asks, a mail that a fooled review cleared asks when it reaches somebody not named, and money asks though it was asked for.
- On a throwaway server with the local model: "Every weekday at 8, give me the tide times" made the schedule with no card.

## Provisional

Not tried on a real mailbox or calendar. The owner's try: ask for one change on his own calendar, and one mail to somebody he names.
