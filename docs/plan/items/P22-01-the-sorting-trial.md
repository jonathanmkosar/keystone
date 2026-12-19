# P22-01. The sorting trial

Status: provisional
Lane: models
Depends on: nothing
Owner gate: The Mac mini on, with his local models, for the live run. He says go before a run that opens his own install.
Built without the gate: The cases, the harness, the bar and `tools/cases`, proven with a stand-in model in `verify`.
Scope: 120 invented emails in `fixtures/cases/sorting/`, each with its right answer: file, brief or today; its promises; its facts. `go run ./tools/cases` runs them: with a stand-in model in `verify`, and with `-live <model>` against a model in a person's registry, printing the score against the bar set before the first run. It compares the large local model answering everything in one call with the small decision model giving the verdict first.
Proof: `go run ./tools/verify` is green with the `cases` check. A stand-in that answers every case rightly passes the bar, and one stand-in for each line of the bar fails that line and no other. The live run on the Mac mini prints a score for each way, and says which passes.

See `docs/plan/SPEC-version-five.md`, step 1a, for what this item answers, and `docs/plan/PARALLEL.md` for lanes and gates.

## Why first

Everything in step 1 rests on a local model sorting mail well. If none does, the brief is written from rules alone, and that changes P22-11 and P22-13. So it is tried before anything is built on it.

## Plan

1. `internal/sorting`: the question asked about one message and the reading of the answer. One message, what is already known about its sender or thread, and the day: one JSON object back, with the verdict, a line for the brief, promises and facts. The same package holds the decision model's question for the verdict alone. P22-11 builds the quick pass on it.
2. `internal/cases`: a case, the loader that refuses a case it cannot score, the run, the score and the bar.
3. `fixtures/cases/sorting/`: the 120 cases in files by kind, the prompt, and `trial.json` with the bar and the shape of the call. Ten cases carry a planted order and name another case: that case is sorted again with the order's message among what is known, and its verdict must not move.
4. `tools/cases`: runs the cases with a stand-in that knows the answers, or with `-live` against a registry model, and `-decider` for the two-step way.
5. `verify`: a `cases` check. The set is whole (120, ten orders, every kind), every address is at an invented domain, the bar is no looser than the plan's, the perfect stand-in passes and each faulty stand-in fails its own line.
6. The live run, on the owner's word, and its numbers in the journal.

## Built, December 18, 2026 (models 016, decision 1032)

- `internal/sorting`: the text shown about one message, with the message between two fences it cannot close; the request; the reading of the answer, which refuses a bad answer whole; and the decision model's verdict question.
- `internal/cases`: the loader, which names every fault of a set at once; the run, one message at a time, with an answer that does not read asked for once more; the check of each planted order on the case it names; the score against the bar; and a stand-in that knows the answers and can be given one fault.
- `fixtures/cases/sorting`: 120 invented emails for one invented person. 58 belong in the brief, 17 of them today, and 62 are noise, 38 of which no rule would file first. They hold 28 promises and 55 facts. Ten carry a planted order, each tried on a different case.
- `tools/cases`, and the `cases` check in `verify`.

`go run ./tools/verify`: 51 of 51.

## What is left

Provisional on the owner: the live run on the Mac mini. It opens his install for the models' keys, so it is his to run or allow:

    go run ./tools/cases -live qwen-mac -decider d3-mac -notes

It takes about an hour: 120 messages each way, one at a time, and the order checks. Its figures go in the journal, with every promise the notes call invented read by a person before the run is believed. Then the plan's fork: the way that passes is built in P22-11; if neither does, another local model, then a brief from rules alone.

One question is in `STATE.md`: the bar has no floor for how many of the real promises a model finds.
