# P8-07. Research suggested before the reply

Status: provisional (the card's look waits on the agent mockups, P1-05)
Lane: agents + interface
Depends on: P14-03
Owner gate: Approval of the agent mockups (P1-05), for the card only.
Built without the gate: The server side in full; the card from the tokens, provisional.
Scope: The card (the plan made first, the budget, the time, three answers, Edit plan); the verdict's `kind` question; the card when the answer is research with enough confidence, and "Research this instead" below it; `research.suggest` and `research.suggest_confidence`; `kind` and the person's choice kept with the verdict. The verdict question touches the models lane's router: say so in the journal.
Proof: The spec's proof for the card and for suggestions.

See `docs/plan/SPEC-research-suggested.md`, "The card" and "Suggested before the reply", for the design this item delivers; `docs/plan/PLAN.md` for the intent; and `docs/plan/PARALLEL.md` for lanes and gates.

## Plan

Branch `agents/p8-07-research-suggested`, cut from `reboot`.

**The router (models lane's code, kept small and in its own lines).** `internal/router/kind.go`, new: the `kind` question, a choice of `answer`, `search` or `research`, its options' words, and reading its answer. `router.Input` gains `Kinds` (the choices to ask; empty asks nothing, so every caller today is unchanged, and P8-09 adds `extend`), and `router.Record` gains `Kind` and `KindProbability`. In `Route`: one line adds the question to the request, one line reads its answer. No extra call: the question rides on the verdict the router already asks, so a message with one candidate, or a chat off Auto, has no `kind` and no suggestion. The fake provider leaves out a recorded answer to a question the request did not ask, so one recorded verdict serves both.

**The turn (`internal/turn/research.go`, new).** A hook, `ResearchOffers`, that the research runner gives the turn runner when it is bound (`SetResearchOffers`), since `turn` cannot import `research`. A turn asks `kind` when the hook is set, `research.suggest` is on, the turn is the person's own (not an unattended run's, not a retry, not "Try a stronger model", not a turn resumed after an approval) and the chat is not a research task's own. After the person's message is written: `kind` is `research` at or over `research.suggest_confidence`: the research runner makes a task for the card (its plan runs at once), the turn writes Keystone's short card message as its reply and ends with no model call. `research` under the level: the turn answers as usual and its verdict is marked to carry "Research this instead". The verdict's row keeps `kind`, its probability, how research was offered (`card` or `action`), the task, and the person's answer (`started`, `edited`, `answered`). Lines changed in `auto.go` and `runner.go`: the input's kinds, the record kept on the turn's route, the verdict's columns, one call in `work`.

**Research (`internal/research/card.go`, new).** A task made for the card is an ordinary task with `card = waiting`: its plan step runs as today, under the task's own budget and request id; when the plan is read the task waits, with no goroutine, and does not count as open. The answers: `POST chats/{id}/research/{research}/start` (with an optional edited plan: Start research, or Edit plan), `POST .../answer` (Just answer: the task ends unstarted, with no note, and for a card shown in place of the reply a retry of that reply is sent as an ordinary turn, so the answer is a branch beside the card), `POST chats/{id}/research/cards` with a turn id ("Research this instead": the card for a reply that carries the action). `GET chats/{id}/research` gains `offers`. A card left unanswered does nothing. Lines changed: the task's columns and `scan`, `StartBody`'s hidden card, `open`'s count, one line each in `work`, `show` and `Bind`.

**Settings.** `research.suggest` (tenant, true), `research.suggest_confidence` (install, 0.7), and `research.minutes_per_part` (install, 3) for "about how long", in `settings/agents.json`. Read when used, so no restart.

**The card on the screen.** `web/app/src/ResearchOffer.tsx` and `researchOffer.css`, new: drawn in place of a card reply, or below a reply with "Research this instead": the question, the plan once it is made (a line while it is made), the budget, about how long, why, and Start research, Just answer, Edit plan (change, add, remove parts, then start). From the tokens in `design/README.md`; provisional on the agent mockups (P1-05). Plain words in `researchOfferWords.ts` with a test.

**Proof.** `go test ./internal/research` on the real server, the turn runner, a recorded verdict from the fake provider and the scripted researcher: a message sorted as research with enough confidence shows the card with a real plan and the budget, no part starts before an answer, Start research starts the task with that plan, Just answer answers it as a branch, Edit plan starts it with the edited parts; with less confidence the reply carries "Research this instead", which opens the card; `research.suggest` off: no card and no `kind` asked; the verdict keeps `kind` and the answer; a task's own chat and an unattended run are never offered research. `go test ./internal/router` for the question. Recorded exchanges in `fixtures/test-tenant/turns/research-suggested.json`. `verify` green.

**Left for later, with seams.** P8-08 (`propose_research`) makes a card through the same task and answers (`Offer` with an offer of its own); P8-09 adds `extend` to `Kinds`.

## Result

Built on `agents/p8-07-research-suggested`; journal `docs/journal/2026-11-28-agents-021.md`, decisions 0800 to 0805, contract in `docs/architecture/research-mode.md` ("The card, and research suggested before the reply").

- The server side is whole: the verdict's `kind` question (`router.Input.Kinds`, `Record.Kind`), the card in place of the reply at or over `research.suggest_confidence`, "Research this instead" under it, the card's task made with its plan first and waiting for the answer, Start research, Edit plan and Just answer, `research.suggest` off asking nothing, and `kind`, the offer, the task and the answer kept on `router_verdicts`.
- The proof passes on the fake provider and the test tenant's recorded exchanges (`internal/research/card_test.go`, `internal/router/kind_test.go`, `internal/adapters/fake/asked_test.go`, `web/app/test/researchOfferWords.test.ts`), and the card was seen in a browser on the recorded ladder.
- Provisional: the card's look, on the agent mockups (P1-05). Assumed: no suggestion off Auto (decision 0800); the level 0.7 and three minutes a round until real research has run.
- Seams: P8-08 makes its card through `Runner.Start` with a card of its own offer and the same answers; P8-09 adds `extend` to the kinds.
