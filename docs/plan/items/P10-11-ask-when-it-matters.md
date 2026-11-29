# P10-11. Ask only when it matters

Status: provisional (the owner's live check, a flight search filled with no card; the agent mockups, P1-05, for the card's words)
Lane: agents
Depends on: P10-03, P10-09, P10-10
Owner gate: The live check: a flight search filled with no card. The agent mockups (P1-05), for the card's words only.
Built without the gate: Everything, proven on stand-in pages on this machine.
Scope: A browser call that only browses is reading, not a side effect: Keystone decides it for each `browser_click` and `browser_type` call from the element as the browser reads it (kind, form and method, link, words), never from the model's input; the ask words and personal-data patterns that still ask; on a signed-in site, only links, tabs that send no form, and search fields browse; the card's reason in plain words; the agent asks a question in the chat when a step fails twice or it cannot tell what the person wants; `agents.browser_browse_free` and `agents.browser_ask_words`; new cases in verify's approval check. `approval.Decide` and the fixed rules check are unchanged; a decision record says what of P10-03's and P10-09's decisions still holds.
Proof: Every line of the spec's proof.

See `docs/plan/SPEC-ask-when-it-matters.md` for the design this item delivers, `docs/plan/PLAN.md` for the intent, and `docs/plan/PARALLEL.md` for lanes and gates.

## Plan

Branch `agents/p10-11-ask-when-it-matters`, from `reboot` at c538bed.

- **The rule, in the guard** (`internal/tools/browser/guard/browse.go`): `Judge` takes one click or typing as plain values (the element as the browser describes it now, the text, the signed-in site, the ask words, the person's names) and says whether it only browses, and if not, why. `guard.Element` gains what the rule reads: the element's own text, value and title, its link as written, its menu mark, its form's method and the fields of its form. The browser's describe script reads them; nothing comes from the model's input.
- **The browser** (`internal/tools/browser/browse.go`): `LookForCall` reads the element from the chat's page, judges it with the person's settings, and notes the answer for the call. `browser_click` and `browser_type` keep `ReadOnly: false` and gain a per-call hook, `tools.Tool.ReadsOnly`, which answers true only for a call the turn noted as browsing. The tool's frame judges the element again just before it acts, and refuses a noted call that no longer browses. While a browsing call runs, the page may send nothing to a signed-in site.
- **The registry** (`internal/tools/tools.go`): `Run` passes `t.ReadOnly || t.ReadsOnly(call)` to `approval.CheckCall`, still never for a call that reaches others. `approval.Decide`, `Check`, `CheckCall`, `CheckReach` and the fixed rules check are unchanged.
- **The turn** (`internal/turn/approvals.go`): a call that browses goes to `Decide` as reading and not as signed in; the card's why is the plain sentence for a browser call that asks after outside content or on a signed-in site.
- **The question**: a paragraph `agents.ask_when_unsure_text` added to the standing instructions when a call offers tools.
- **Settings**: `agents.browser_browse_free` (person, on) and `agents.browser_ask_words` (install).
- **Proof**: guard tests; browser tests with the fake and the real browser on stand-in pages; turn tests with the fake model; recorded turns `fixtures/test-tenant/turns/browse-freely.json` and new cases in verify's approval check, proven against a mutation.

## Result

Built as planned; `docs/architecture/browser-use.md` ("Browsing freely") and `approvals.md` describe it, decisions 0890 to 0894 say why, and `docs/journal/2026-11-29-agents-024.md` has what was run.

- **Browses**, even after the chat read a page: a link, a tab, a menu, a filter or sort, a date in a picker, Show more, a search button, an option; typing a place, a date or a number of travellers; sending a form whose fields hold only such text. On a signed-in site only a plain link, a tab or a menu that sends no form, and typing into a search field; while any browsing call acts, nothing is sent to a signed-in site.
- **Asks**: a click whose words are on `agents.browser_ask_words`; typing personal data or into a field that asks for it; a click that sends a form asking for personal data; on a signed-in site everything else, whatever its words, and an element Keystone cannot read. The card says why in plain words.
- **Unchanged**: `approval.Decide`, `Check`, `CheckCall`, `CheckReach`, the fixed rules check, `guard.SideEffect`, the tools' `ReadOnly: false`, and `browser_type`'s refusals.
- **The question**: `agents.ask_when_unsure_text`, added to the standing instructions of a call that offers tools.
- **Proof**: every line of the spec's proof, on stand-in pages on this machine, with the fake model, the fake browser and Microsoft Edge. `verify`'s approval check fails if a buy, delete, send or personal-data call, or a POST button on a signed-in site, runs without an answer after outside content; it was seen to fail against two mutations.
- **Provisional**: the owner's live check, and the card's words on the agent mockups (P1-05). The owner's questions, with recommended answers, are in the journal entry.
