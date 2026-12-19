# 1043. One answer covers a task, and only the person's own answer gives it

December 19, 2026 · decided in P10-23 · amends [0220](0220-the-rule-decides-each-call-and-an-approval-covers-one-call.md)

## The question

The owner asked for an agent that "is not bothering me and just does what I say", and then that Keystone ship permissive. Decision 0220 made an approval cover one call. After the chat reads anything from outside, every changing call asks, and every click on a signed-in site asks. Can one answer cover a task without loosening fixed rule 2?

## The decision

**Yes: a leave.** The agent asks once with `allow_task`, naming the task, the sites it will click and type on and the tools it will use. The person's answer to that card lets those calls run without asking, for `agents.task_leave_lasts` in that chat.

**The rule stays in the guard.** `approval.Decide` reads the leave. A `Leave` is made only by `GaveLeave` from an approved `Answer` to the leave card, and the turn builds that answer only from a row the approval route wrote when the person answered.

**A leave never covers:** a call that reaches other people; `browser_pay`; a click or typing the browser's guard judged as paying, buying, sending, posting, deleting, personal data or unreadable; a tool set to `never`; a site or tool the card did not name; the leave card itself.

**The leave card always asks,** and `always` is refused for it.

**A call under a leave is recorded as standing,** never as the person's own answer to that call.

## Why

- His words are the gate the item waited on. They ask for fewer cards, and the item's recommendation was this part and the key tool (built in P10-24).
- Fixed rule 2 says content the agent read never grants approval. It does not say an approval is one call wide. The answer here is still his, to a card Keystone drew that names everything it covers.
- What a planted page most wants is outside every leave, so the worst a page can do under one is plain work on a site he named for a task he gave.
- No new table: the leave is the approval's own row. Nothing new holds state that could drift from the record.

## What it costs

- **A page read during the task can steer plain clicks on a named site** for up to half an hour. Before, each such click showed him a card. The grave kinds still do.
- **A named tool runs whatever it does.** If he allows a card that names a tool that deletes, it deletes without a second card. The card names each tool, and reaching other people still asks.
- **A leave cannot be taken back early** except by deleting the chat. It lapses by itself.
- **The time on the card is the value at start;** the turn reads the setting fresh. They differ only between a change and the next start.

## What was not chosen

- **A new table of leaves.** It would be a second record of an answer the approvals table already holds.
- **A leave by kind of action** ("make a key", "fill this form"). Nothing can check that a click is of a kind the model named. A site and a tool can be checked.
- **Sites trusted always, with no task.** Held: it is the part a bad page could lean on longest.
- **Letting `always` answer the leave card.** Then no person would have answered anything.
