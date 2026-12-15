# P10-21. Suggested prompts on the new chat screen

Status: provisional
Lane: interface
Depends on: P4-04, P7-04, P8-03, P8-04, P10-07
Owner gate: The owner's look at the built row. He liked the row of quick buttons on his "Keystone UI audit fixes" canvas; there is no mockup file in `design/screens/` for it yet.
Built without the gate: Everything, drawn from the tokens.
Scope: Up to four quick buttons under the composer on the new chat screen, on a computer and a phone. Keystone picks them itself by rules over what it already keeps, with no model call. In order: something that needs the person (a connector whose sign-in is gone, a scheduled run that failed today or waits for an answer), which goes to the fix; a scheduled task to run now, the first that has not run or has failed today, which starts its run and opens its chat; the most recent chat or research the person started that is still under way or was active in the last day, which opens it; and the standing ones that depend on what is set up, "Ask my wiki" with a knowledge store and "Start a research report" while research can start, which fill the composer or switch the mode and send nothing. One route answers the list for the signed-in person, so the rules are in one place and the page only draws. A sub-agent's chat is never offered, and an incognito new chat shows none.
Proof: Tests for each rule, the order and the empty case; the web build and tests; the buttons seen working at a computer's width and a phone's in the browser; verify green.

See `docs/plan/PLAN.md` for the intent and `docs/plan/PARALLEL.md` for lanes and gates.

## Contract

`GET /api/v1/suggestions` answers `{ "on": bool, "suggestions": [ { "kind", "source", "label", "says", "action": { "type", "to", "schedule_id", "chat_id", "text" } } ] }`.

- `kind`: `needs_you`, `run`, `continue` or `standing`. A `needs_you` button is drawn in the soft copper accent.
- `source`: what the small icon shows: `connector`, `schedule`, `chat`, `research` or `wiki`.
- `label`: the button's words, cut to fit one pill. `says`: the whole sentence, for the tooltip.
- `action.type`: `open` (go to the app's path in `to`), `run_schedule` (POST `schedules/{schedule_id}/run`, then open the run's chat), `open_chat` (open `chat_id`), `compose` (put `text` in the composer) or `research` (turn the Research control on). None sends a message.
- `on` is false, with no suggestions, when the install's switch or the person's own is off.

## Plan

On the branch `interface/p10-21-suggested-prompts`.

1. `internal/suggestions`: the rules as one plain function over facts (`Pick`), the facts read from the person's store (connectors, schedules through the scheduler's `List`, the chat record's tables, the knowledge store setting, research's terms), and the route. One line in `internal/app/app.go`.
2. `internal/connectors`: say whether a connector's recorded problem is a sign-in that is gone, and record it when a Google tool call meets one, so the button appears without a visit to Settings.
3. `settings/interface.json`: the install's switch, the most buttons, how recent "continue" reaches and how long a label may be; the person's own switch and the wiki starter.
4. `web/app`: `suggestionRules.ts` (what a button does, what is shown), `Suggestions.tsx` (the call and the row) and `suggestions.css` (the row, from the tokens, 44 px, real buttons, a focus ring), and the Start screen: the composer takes a starter and the row sits under it.
5. Tests: each rule, the order, the cut and the empty case in Go; the route for two people; the page's rules in `web/app/test`.
6. Docs: `docs/architecture/suggestions.md`, a decision record (with learned suggestions as the next step), the journal, this item's status.

## Result

Built on December 2, 2026, journal interface 024, decision 1000. Provisional on the owner's look: there is no mockup file in `design/screens/` for the row.

- `internal/suggestions`: `Pick` (the rules), `Read` (the facts for one person) and `Routes` (`GET /api/v1/suggestions`). Beyond the scope's examples, a scheduled run waiting for an answer is offered as "Answer X" with what needs the person.
- `internal/connectors/signingone.go`: `SignInGone`, and a Google tool call that finds the sign-in gone keeps it on the connector, so "Reconnect Google" appears by itself.
- `web/app`: the row under the composer on the new chat screen, on a computer and a phone, and the composer's `fill` prop.
- Settings: `interface.suggestions`, `interface.suggestions_max`, `interface.suggestions_continue_within`, `interface.suggestions_label_chars`, and for each person `interface.suggestions_show` and `interface.suggestions_wiki_starter`.
- Seen working in the browser at a computer's width and a phone's, in both themes, on a check server with the test tenant.

Still to see: the owner's look at the row; "Reconnect Google" with a real sign-in that expired; the phone's row with a real keyboard up.

Next, left out on purpose (decision 1000): suggestions learned from what the person often asks first, a local model proposing them and the person pinning the ones they want.
