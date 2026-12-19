# P10-29. One answer on a signed-in site's card covers the site for the task

Status: provisional: waits on the owner's try and his look at the card
Lane: agents
Depends on: P10-09, P10-23
Owner gate: None to build. His try: an errand on a site he is signed in to.
Built without the gate: Everything.
Scope: The owner, December 19, 2026: "I need the streamlined experience, not a approval card never ending." A setting that dropped the cards failed the fixed-rule checks (agents 044). This is the way within them.
Proof: `go test ./internal/turn -run TestOneAnswerOnASignedInSitesCardCoversTheSiteForTheTask`; `npm test` in `web/app` (`approvalWords.test.ts`).

## Built, December 19, 2026 (agents 046, decision 1048)

- A card for a plain click or typing on a signed-in site carries `leave_site`.
- `POST …/approvals/{approval}/approve-task`: the call runs and the person's answer is a leave for that site. Any other card is refused with 409.
- A chat's leaves are read together, each for its own time.
- The web card has a third answer, "For this task", with a line that says what it covers and what still asks.

`docs/architecture/task-leave.md`, "One answer on a card".

## Not built

- The iPhone app's card: it shows Approve and Not now, and its copy of the contract is not updated yet.
- A way to end a leave early.
- The card was not looked at in a browser.
