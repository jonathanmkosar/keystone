# P10-20. Effort as its own page of the model menu

Status: provisional
Lane: interface
Depends on: P10-19
Owner gate: None. The owner's ask of December 2, 2026, with reference screenshots; his look at the built menu on his phone.
Built without the gate: Everything.
Scope: The owner's ask of December 2, 2026: "Can we make the selector of model like this and if you effort it moves those models out and the effort is its own menu. You have the carrot as well to go back". The model menu's models become one card, rows divided by rules, the check at the right end. Under them an Effort row shows the level in force and a caret; it opens the Effort page in the models' place: a back caret, the title Effort, the levels as a card, the thinking line. Picking a level goes back to the models. On a computer and in the phone's sheet alike.
Proof: The web build and tests; verify green; the menu seen at phone size in the browser pane on the released server.

See `docs/plan/PLAN.md` for the intent and `docs/plan/PARALLEL.md` for lanes and gates. There is no mockup: the owner's screenshots are the reference, drawn from Keystone's tokens.

## Plan

Built on `reboot` by the integrator. Decision 0999, journal `docs/journal/2026-12-02-interface-023.md`.

1. `ThinkingPicker.tsx`: `ThinkingSection` becomes `EffortRow` and `EffortPage`; `choose` says whether the level was taken, so a failed pick stays on the page with its problem.
2. `ModelPicker.tsx`: a page state, models or effort, reset as the menu opens; the models in a `model-card`; the Effort row after the notes; arrow keys reach the row and the back caret; Escape and the left arrow on the Effort page go back, not out; back from it, focus is on the Effort row.
3. `model-picker.css` and `thinking.css`: the card, the right-hand check, the row's value and caret, the page's top.
4. Docs: `web.md`, decision 0999, the journal, `STATE.md`.

## Result

Built, December 2, 2026. Journal `docs/journal/2026-12-02-interface-023.md`, decision 0999, "Thinking levels" in `docs/architecture/web.md`. Provisional on the owner's look on his phone.
