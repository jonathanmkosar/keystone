# P14-08. The router's live check

Status: done
Lane: models
Depends on: P14-04, P14-06
Owner gate: Ollama 0.35.1 or later with the decision model pulled; the largest hosted model registered; the owner's ladder set.
Built without the gate: Nothing: this item is the live check.
Scope: The owner's decision model and chat model on his local machine, and his hosted models, through Auto, with the local machine on and then off. The results go in the journal.
Proof: Each step answers a real request. A verdict comes back within the timeout. With the local machine off, the next step answers with the notice.

See `docs/plan/SPEC-router-and-admin.md`, Part 1, "Proof", for the design this item delivers; `docs/plan/PLAN.md` for the intent; and `docs/plan/PARALLEL.md` for lanes and gates.

## Result

Done, December 2, 2026, with the owner's Mac mini decision model `d3:4b` (`d3-mac`), Opus 5.5 added, and his ladder Qwen, Haiku, Sonnet, Opus: each step answered a real request, every verdict came back within the 2 s timeout, and with the Mac mini off the next step answered, with the notice from the second message on. One gap, fixed the same day (decision 0998, journal models 015): the first message after the local machine went down was answered by the fallback chain with no notice and the local model on its route. Journal `docs/journal/2026-12-02-models-014.md`.
