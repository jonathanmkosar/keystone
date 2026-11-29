# 0800. The kind question rides on the verdict, and no verdict means no suggestion

November 28, 2026 · decided in P8-07

## The question

The spec says the router's verdict asks the decision model one more question about each message, `kind` (`answer`, `search` or `research`), and that it costs no extra call (`docs/plan/SPEC-research-suggested.md`). But the router asks for a verdict only on Auto, and only when two or more steps are left after the rules. What happens to a message with no verdict, and how is the question added without changing the models lane's router more than it must?

## The decision

- **`router.Input.Kinds`** lists the choices to ask. Empty asks nothing, so every caller the router had keeps its request exactly as it was. The turn gives `router.Kinds` (`answer`, `search`, `research`); P8-09 adds `extend` the same way. A kind with no words of its own is described by its id.
- **The question is the third question of the verdict's own decision call**, after `step` and `effort`, and its answer is read only after the whole verdict was checked. `router.Record` gains `Kind` and `KindProbability`, which the turn writes to `router_verdicts` with the rest.
- **No verdict, no kind**: a chat off Auto, one candidate, no decision model, a held chat whose decision model may not read it, a timeout, a failure, or an answer that leaves the question out (which is the rules alone, as any incomplete answer is). Such a message is never suggested research, and its reply carries no "Research this instead".
- The code is a new file, `internal/router/kind.go`, and four lines of `router.go`: the field, the record's two fields, one line adding the question and one reading its answer.

## Why

- **"No extra call" is the owner's constraint** (the brief: "the suggestion comes from the decision model the router already calls"). Asking a decision model where the router asks none today would be a call of its own, on every message off Auto.
- **Off Auto the person chose the model.** Research can still be asked for with the Research switch, and P8-08 lets the agent propose it in the middle of a reply.
- **A verdict with no kind is not used**, because the decision model was asked three questions and answered two: that is an answer that does not fit the request, which the router has always set aside.

## What it costs

- A person with no ladder, or with a one-step ladder, never sees a suggestion. The test tenant ships with its ladder empty, so its shipped server shows none until `router.ladder` and `router.decision_model` name its recorded ones.
- The models lane's router changed in its own lines; the journal (agents 021) says so.
