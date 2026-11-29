# 0930. A follow-up on a report is a fourth kind, asked only in a chat with one

November 29, 2026 · decided in P8-09, provisional on the owner's answer on follow-ups

## The question

After a research report, a follow-up is answered from the report, extends it, or starts new research (the owner's assumed answer, `docs/briefs/research-suggested.md`). Who decides which, and when is the question asked?

## The decision

- **The verdict decides, on the call it already makes.** In a chat with a finished report the kind question offers a fourth choice, `extend` (`router.KindsAfterReport`), with words of its own for the decision model. Everywhere else it offers P8-07's three. No call is added, as for P8-07 (decision 0800): off Auto, or with one step left, there is no kind and no card.
- **A chat's finished report** is the newest research task of that chat that is done and whose report is an artifact of that chat. A held task's report kept in its own chat (decision 0524) is not one, and neither is a report whose artifact the person deleted.
- **What each kind does:** `extend` at or over `research.suggest_confidence` shows the card in place of the reply, for a task that extends the report; under it, the turn answers from the report and the reply carries **Extend the report instead**, which opens that card. `research` shows P8-07's card for new research and a new report. `answer` and `search` are ordinary turns, which carry the report (decision 0931).
- The same level, `research.suggest_confidence`, serves both cards: one number for "sure enough to ask before answering".
- The research runner gives the turn runner what it needs through a second interface, `turn.ReportFollowUps`, found on the runner P8-07's hook already holds, so `turn.ResearchOffers` is unchanged.

## Why

- The owner settled that research is suggested and asked about, never started on its own; a follow-up is the same choice with one more answer.
- Asking `extend` where there is nothing to extend would only give the decision model a wrong answer to pick.
- A second interface keeps P8-07's hook, which P8-08 builds on at the same time, as it is.

## What it costs

- A recorded verdict that gives three probabilities fails in a chat with a report, since the kind question then has four options; the turn is routed by the rules alone and answered. The test tenant's recordings for follow-ups give four.
- A report made off Auto can still be followed up only by an ordinary turn or the Research switch.
