# P8-09. Follow-ups on a report

Status: provisional (the owner's assumed answer on follow-ups; the card's look waits on the agent mockups, P1-05)
Lane: agents
Depends on: P8-07
Owner gate: The owner's assumed answer on follow-ups.
Built without the gate: Everything, provisional on that answer.
Scope: The `extend` choice in a chat with a finished report; a small research pass under `research.extend_parts` and `research.extend_budget_usd`, shown on the card; findings written into the same report as a new version, with the change noted and sources numbered across versions; answering from the report.
Proof: The spec's proof for follow-ups.

See `docs/plan/SPEC-research-suggested.md`, "Follow-ups on a report", for the design this item delivers; `docs/plan/PLAN.md` for the intent; and `docs/plan/PARALLEL.md` for lanes and gates.

## Plan

Branch `agents/p8-09-research-follow-ups`, cut from `reboot` at f4276f4. P8-08 builds on the same research code at the same time, so the shared files get added lines, and the new code is in files of its own.

**A chat's finished report.** The newest research task of the chat that is done and whose report is an artifact of that chat (not a held task's report kept in its own chat). `research.Runner` gives it to the turn runner through a second, optional interface beside P8-07's hook, `turn.ReportFollowUps`, found on the same bound runner, so `turn.ResearchOffers` is unchanged.

**Answered from the report.** Every turn of a chat with a finished report carries the report's newest version in its context, as an attached item with a short heading (`research.followup_report_heading`), cut at `research.followup_report_chars`. One added line in `internal/turn/context.go`. The chat already holds the report and is already marked as having read outside content (the note marked it), so no rule changes.

**The `extend` kind.** `router.KindExtend` and its words, added to `internal/router/kind.go`. A turn in a chat with a finished report asks the four kinds (added lines in `researchKinds`). Sorted `extend` at or over `research.suggest_confidence`: the card in place of the reply, for an extension task; under it: the turn answers from the report and the reply carries the action, whose card is an extension (`OpenCard` reads the verdict's kind). Sorted `research`: P8-07's card for new research, as today. Sorted `answer` or `search`: an ordinary turn with the report in its context.

**The extension task.** An ordinary research task made for the card, with five columns of its own (`extends`, `extend_artifact_id`, `extend_version`, `extend_title`, `extend_base`): the report it builds on, its artifact, the version read when it started, its title, and that version's text, so every step builds on the same text. At most `research.extend_parts` parts (Edit plan holds to it too), a budget of `research.extend_budget_usd`. Its plan step is sent `research.extend_plan_prompt` with the report and the follow-up; each part the part brief with the follow-up and the report's question; its write step `research.extend_report_prompt`, the report, the findings and the sources, numbered after the report's own. The columns are read by a query of their own (`followups.go`) so `store.go`'s scan is unchanged.

**The new version.** The write step's reply is one new section. Keystone writes the new version: the report's text up to its Sources, the new section with its citations checked (a report's source keeps its number, a new source cited gets the next one in the order cited, a number that names nothing is taken out), the Sources list with the old lines as they were and the new ones after, and "About this report" with the old lines and one more saying what changed and when. Saved with `artifacts.Update` on the same artifact, under the task's request id, once. A note in the chat says the report was brought up to date.

**Settings** in `settings/agents.json`: `research.extend_parts` (install, 2), `research.extend_budget_usd` (tenant, 1), `research.extend_plan_prompt`, `research.extend_report_prompt`, `research.followup_report_chars` (install, 20000), `research.followup_report_heading`. Read when used.

**The screen.** The card says it extends the report, with its title; Edit plan holds to the extension's parts; the action below a reply reads "Extend the report instead". Added lines in `ResearchOffer.tsx`, `researchOfferWords.ts`, `researchCalls.ts`.

**Proof.** `go test ./internal/research` (`followups_test.go`) on the real server and turn runner, with the fake provider's recorded verdicts and the scripted researcher, and the stand-in search: a report; a follow-up sorted `extend` shows the card with a plan of at most two parts and a $1 budget; Start research runs it, and the same artifact gets version 2 with the old text, the new section, the old sources under their numbers and the new ones after, the change in "About this report", and an invented citation taken out; a follow-up sorted `answer` is an ordinary turn whose context carries the report; with less confidence the reply carries the action and its card is an extension; a chat with no report is not asked `extend`. Plain functions in `followups_test.go`. `go test ./internal/router` for the fourth kind. `npm test` for the words. `verify` green.

## Result

Built on `agents/p8-09-research-follow-ups`; journal `docs/journal/2026-11-29-agents-028.md`, decisions 0930 to 0934, contract in `docs/architecture/research-mode.md` ("Follow-ups on a report").

- In a chat with a finished report the verdict also offers `extend`. Sorted so at or over `research.suggest_confidence`, the card stands in place of the reply for a task that extends the report (at most `research.extend_parts` parts, a budget of `research.extend_budget_usd`); under it, the reply carries "Extend the report instead". Sorted `research`, P8-07's card for new research. Every turn of the chat carries the report, so a follow-up sorted `answer` is answered from it.
- Started, the extension's findings become the next version of the same artifact: the old text, one new section with its citations checked, the old sources under their numbers and the new ones after, and the change under "About this report". A note says the report was brought up to date.
- The proof passes on the fake provider's recorded verdicts and turns and the stand-in search (`internal/research/followups_test.go`, `internal/router/kindextend_test.go`, `web/app/test/researchOfferWords.test.ts`). Not seen in a browser.
- Provisional: the whole item, on the owner's answer on follow-ups; the card's look, on the agent mockups (P1-05). Assumed: every turn carries the report (0931); an extension builds on the version it read (0932); a report only grows (0933).
