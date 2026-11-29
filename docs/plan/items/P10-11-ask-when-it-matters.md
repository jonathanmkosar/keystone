# P10-11. Ask only when it matters

Status: todo
Lane: agents
Depends on: P10-03, P10-09, P10-10
Owner gate: The live check: a flight search filled with no card. The agent mockups (P1-05), for the card's words only.
Built without the gate: Everything, proven on stand-in pages on this machine.
Scope: A browser call that only browses is reading, not a side effect: Keystone decides it for each `browser_click` and `browser_type` call from the element as the browser reads it (kind, form and method, link, words), never from the model's input; the ask words and personal-data patterns that still ask; on a signed-in site, only links, tabs that send no form, and search fields browse; the card's reason in plain words; the agent asks a question in the chat when a step fails twice or it cannot tell what the person wants; `agents.browser_browse_free` and `agents.browser_ask_words`; new cases in verify's approval check. `approval.Decide` and the fixed rules check are unchanged; a decision record says what of P10-03's and P10-09's decisions still holds.
Proof: Every line of the spec's proof.

See `docs/plan/SPEC-ask-when-it-matters.md` for the design this item delivers, `docs/plan/PLAN.md` for the intent, and `docs/plan/PARALLEL.md` for lanes and gates.
