# P10-30. One answer on a card covers the task

Status: provisional: waits on the owner's try in his own chat
Lane: agents
Depends on: P10-23
Owner gate: None to build. His words of December 19, 2026, with a browser connector added: "a lot of approve cards that seem to be redundant and overkill". His try: the same errand, answering the first card "For this task".
Built without the gate: Everything on the server and in the web app.
Scope: A third answer on the approval card, "For this task". The call runs, and for `agents.task_leave_lasts` in that chat every tool of the call's connector runs without asking, or the call's tool alone when it is the server's own. Reaching other people still asks.
Proof: `go test ./internal/turn -run TestOneAnswerOnACardCoversTheConnectorForTheTask`: the first card of a connector's tool offers the answer and says what it covers; answered so, the connector's other changing tool runs with no card after the chat read a notice that told the agent what to do, in that turn and the next; another tool still asks and offers a leave for itself alone; a call that reaches someone and the leave card offer none, and the route refuses them with 409; another chat has no leave. `npm test` in `web/app` (`approvalWords.test.ts`).

## Built, December 19, 2026 (agents 048, decision 1050)

[task-leave.md](../../architecture/task-leave.md), "For this task, on any card".

## Not here yet

- The iPhone app draws the card with two answers until its own repo follows.
- A leave cannot be taken back before it lapses, short of deleting the chat.
