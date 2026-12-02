# Suggestions on the new chat screen

Folders: `internal/suggestions`, a sign-in that is gone in `internal/connectors/signingone.go`, and the row in `web/app/src/` (`Suggestions.tsx`, `suggestionRules.ts`, `suggestions.css`)

Up to four quick buttons under the new chat's composer, such as "Run my morning brief". Keystone picks them itself, by rules over what it already keeps, with no model call. Built in P10-21 from the owner's pick on his "Keystone UI audit fixes" canvas; the row is provisional on his look, see "Provisional" at the end. Decision [1000](decisions/1000-suggestions-are-rules-over-what-is-kept.md).

The rules are in one place, the server. The page asks for the list and draws it.

## The rules

`Pick` is one plain function over `Facts`. It offers, in this order, and keeps at most `interface.suggestions_max`:

| Order | Kind | What is offered | Pressing it |
| --- | --- | --- | --- |
| 1 | `needs_you` | **Reconnect X**: a connector of the person's that is on and whose last try failed because its sign-in is gone. Gmail and Calendar share one sign-in, so they are one button, "Reconnect Google". | Opens Settings, Connectors. |
| 1 | `needs_you` | **X failed**: a scheduled task whose newest run failed today, in the person's time zone. | Opens Scheduled, where the run says why. |
| 1 | `needs_you` | **Answer X**: a scheduled run under way with a tool call that waits for the person. | Opens the run's chat, where the card is. |
| 2 | `run` | **Run my X**: the first scheduled task, oldest first, that has not run today or whose run today failed. A paused schedule counts: run now is how one is run. Passed over: a schedule with a run under way (a second run is refused), a one-time schedule, and a wiki upkeep job's schedule. | Starts the run with `POST schedules/{id}/run` and opens its chat. |
| 3 | `continue` | **Continue X**: the most recent chat the person started that has a reply, a background task or research under way from it, or whose last message is within `interface.suggestions_continue_within`. With research under way it wears the research icon. | Opens the chat. |
| 4 | `standing` | **Ask my wiki**: `knowledge.adapter` is not `none`, and `interface.suggestions_wiki_starter` is not empty. | Puts the starter in the composer, for the person to finish. |
| 4 | `standing` | **Start a research report**: a research task could start now, which is while the switch that pauses every agent is off and the person has room for one more. | Turns the composer's Research control on. |

Nothing a button does sends a message.

The most shown cuts from the end, so what needs the person is never the one left out. With nothing to offer the list is empty and the screen is the greeting and the composer, as before.

**Chats that are never offered.** "Continue" names only a chat the person started: one with a message of theirs that is not archived and not incognito. The chat a sub-agent works in is never offered, nor a background task's, a scheduled run's, a wiki job's or a research task's own chat. `chatsToCarryOn` reads the tables of the parts that keep those marks, as the table of every chat does, and changes nothing in them.

**An incognito new chat shows none.** The switch is the page's own state, so the page leaves the row out while it is on (`shownSuggestions`).

**Labels.** A schedule's name, a chat's title or a connector's label in a button is cut to `interface.suggestions_label_chars`, at the end of a word where it can be, with an ellipsis. `says` holds the whole of it in a sentence, which is the button's tooltip. A schedule's name reads as a person would say it: "Morning brief" is "my morning brief"; a first word in capitals, as "NOAA tides", is left as written.

## A sign-in that is gone

What Keystone knows of a connector's sign-in is the connector's kept problem, the words of its last failed try. `connectors.SignInGone` says whether those words are one of the package's own errors for a sign-in that no longer works: a Google refresh token Google no longer takes, a Google connector with no sign-in stored, or a server that refused the token it was sent. A connector that is off needs nothing.

Before P10-21 only the Check button on Settings kept that problem for Google. Now a Google tool call that finds the sign-in gone keeps it too (`noteSignInGone` in `signingone.go`), so the button appears after the run that came back empty, without a visit to Settings. A sign-in made again, or a check that passes, clears it.

Not known today, so not offered: a signed-in browser site (P10-09) whose site ended the sign-in, since nothing is kept when its cookies go; and an admin's shared connector, which the person cannot fix.

## The route

`GET /api/v1/suggestions` answers for the signed-in person, on the store the shell hands it.

```json
{
  "on": true,
  "suggestions": [
    {
      "kind": "needs_you",
      "source": "connector",
      "label": "Reconnect Google",
      "says": "The sign-in for Google no longer works. Connect it again on Settings, Connectors.",
      "action": { "type": "open", "to": "/settings/connectors" }
    },
    {
      "kind": "run",
      "source": "schedule",
      "label": "Run my morning brief",
      "says": "Run Morning brief now, in a chat of its own.",
      "action": { "type": "run_schedule", "schedule_id": "03566aa98e925718" }
    }
  ]
}
```

| Field | Values |
| --- | --- |
| `on` | False, with no suggestions, when `interface.suggestions` is off for the install, the person's `interface.suggestions_show` is off, or `interface.suggestions_max` is 0. |
| `kind` | `needs_you`, `run`, `continue`, `standing`. |
| `source` | `connector`, `schedule`, `chat`, `research`, `wiki`: what the small icon shows. |
| `action.type` | `open` with `to`, a path of the app; `run_schedule` with `schedule_id`; `open_chat` with `chat_id`; `compose` with `text`; `research`. |

A part of the facts that cannot be read, such as the schedules, offers nothing and is written to the server's log; the rest is still offered.

| Exported | What it is |
| --- | --- |
| `Pick(facts, limits)` | The rules: the suggestions for the facts, in order. |
| `Read(ctx, s, reg, src, now)` | The answer for one person: the settings, the facts, then `Pick`. It also returns the parts that could not be read. |
| `Routes(Options)` | The one route. `Options` holds `Sources`, the log and a clock. |
| `Sources` | `Schedules`, the scheduler's `List`, and `Research`, whether a research task could start now. `internal/app/suggestions.go` fills both. |
| `Facts`, `Connector`, `Schedule`, `Chat`, `Limits` | What the rules read. |
| `Suggestion`, `Action`, `Reply` | The shapes above. |
| `Cut(s, most)` | A name or title cut to fit a label. |

## Settings

In `settings/interface.json`.

| Setting | Default | Who | What it does |
| --- | --- | --- | --- |
| `interface.suggestions` | on | install | The switch for everyone. |
| `interface.suggestions_max` | 4 | install | The most buttons, 0 to 8. |
| `interface.suggestions_continue_within` | 24h | install | How recent a chat is still offered as Continue. |
| `interface.suggestions_label_chars` | 28 | install | The most characters of a name or title in a label, 8 to 80. |
| `interface.suggestions_show` | on | the person | Their own switch, an everyday row under Chats and styles. |
| `interface.suggestions_wiki_starter` | "Look in my wiki and tell me what it says about " | the person | What Ask my wiki puts in the composer. Empty takes the button away. |

## The row

`Suggestions.tsx` draws the list under the composer on the new chat screen and does what a button says. `suggestionRules.ts` holds what the page works out, with no page in it, so it is tested as it is: reading the answer and leaving out a suggestion it does not understand, showing none in an incognito new chat, the icon for each source, and where a press goes. A button only ever opens a path inside Keystone (`appPath`).

- Each is a real `button`, 44 pixels high, with the server's sentence as its tooltip and a 2 pixel focus ring in the accent.
- Every colour is a token, so both themes are drawn from one sheet. A `needs_you` button is the soft accent, `--soft` with `--softink`; the others are `--raised` with a `--line` border and a copper icon.
- On a computer the row wraps and is centred under the composer. On a phone the composer is at the foot, so the row is one line that scrolls sideways, and it waits while the composer has the focus and the keyboard has the room.
- "Ask my wiki" fills the composer through its `fill` prop: into an empty box only, never over what was typed, with the caret at the end. "Start a research report" turns the Research control on and gives the composer the focus.
- "Run my X" shows "Starting…" while the run is made, then opens its chat; if it cannot start, the reason is said under the composer.

## How it is proven

- `internal/suggestions/rules_test.go`: each rule, the order, the most shown, the empty case, the cut of a label and a schedule's name inside one.
- `internal/suggestions/read_test.go`: a new person is offered nothing; a sub-agent's chat and the other chats a person did not start are never offered; the facts are read from the connectors, the schedules in the person's time zone, the knowledge store setting and research; the switches and the bounds; the route answers for one person alone and not without a session.
- `internal/connectors/signingone_test.go`: a Google tool call that finds the sign-in gone keeps it, the connector that was not called is as it was, off needs nothing, and a new sign-in clears it.
- `web/app/test/suggestionRules.test.ts`: the page's rules, and that the row's sheet writes no colour out and keeps 44 pixels and the focus ring.
- The route is walked with every other by verify's tenant isolation, calls recorded and no keys in output checks.
- Seen in a browser on a check server with the test tenant, at a computer's width and a phone's, in both themes: the four buttons with a refused connector first in the soft accent; Ask my wiki filling the composer; Start a research report turning Research on; Run my morning brief starting the run and opening its chat, and not offered again after; Continue and Reconnect opening the chat and Settings, Connectors; none with Incognito on.

## Provisional

- **The look.** There is no mockup file in `design/screens/` for the row. It follows the owner's canvas as described: pills, a small copper icon, the one that needs the person in the soft accent and first. Where the row sits with the Incognito switch on a computer, and one scrolling line on a phone, are this build's choices.
- **"Reconnect Google" has not been seen with a real Google sign-in that expired.** It is proven on the stand-in Google server and, in the browser, with a connector whose server refused its token.
- **The phone's row hiding while the composer has the focus** was not seen with a real keyboard.

## What comes next

Suggestions learned from what the person often asks first: a local model proposing them from the opening messages of their chats, and the person pinning the ones they want kept. It was left out on purpose (decision 1000): the rules need no model and say nothing that is not so.
