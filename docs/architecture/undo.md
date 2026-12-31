# What was done, with how to undo it

Folders: `internal/undo` (the list), `internal/turn/done.go` (the turn's side and the routes), `internal/google/undo.go`, `internal/connectors/undo.go` and `internal/schedules/undo.go` (the ways back), and the screens in `web/app/src/Done.tsx`

After an agent changed something, the person sees what it did, and an Undo where there is one. Built in P23-02, decision [1120](decisions/1120-what-was-done-is-listed-and-undone-by-code.md).

## How a thing gets on the list

A tool says so as it runs: `undo.Can` with what it did and how that is taken back, or `undo.Cannot` with why it cannot be. The turn listens around each call (`undo.Listen`) and keeps what it heard. A tool that changes something outside Keystone and says nothing, a connector's, is kept as one row a reply, counted, with "Keystone knows no way to undo this". A tool that only reads leaves nothing.

| Done | Undo |
| --- | --- |
| An event added, changed or deleted | Taken off, put back as it was, or brought back. Google tells its guests, and the person is asked once more first. |
| A draft saved | The draft is deleted. |
| An email sent | None: a sent email cannot be taken back. |
| A scheduled task made, changed, paused, resumed or deleted | Deleted, put back, switched back, or made again without the record of its past runs. |
| A scheduled task run now | None. |
| A skill or a hook kept or changed | Removed, or put back as it was. |
| Anything of another connector | None. |

## Undo

`Ways.Undo` runs a way back once. The row is marked first, so of two presses one is refused, and a way back that fails unmarks it, so it can be tried again. Both ends are in the audit log as `undo <tool>`.

**A thing that changed since is left as it is.** The way back holds what the tool left behind, Google's own version mark for an event, and refuses when it is no longer so.

**Nothing a model writes reaches a way back.** What it is given was kept by the tool's own code, from the answer it got. The press is the person's own act, so it needs no approval card (fixed rule 2).

## The routes

| Route | What it does |
| --- | --- |
| `GET /api/v1/done?chat=&before=` | What was done, newest first, 50 to a page. |
| `POST /api/v1/done/{thing}/undo` | Undoes one. 409 `changed` with why it was left, 409 `cannot`, 502 `failed` when it can be tried again. |

## The table

`done_things` in the person's store, in `internal/tenant/migrations/20261230T180000_done_things.sql`. Its rows go with their chat.

## On the screen

Under the reply that did it: one line a thing, with Undo, or an i that says why there is none. What a connector's tool left unsaid is not shown there. The Today page's **Done** tab, `/brief/done`, has all of it by day, each with its chat. The iPhone app has the same two.

## Checked by

- `go test ./internal/turn -run 'WasDone|TakenBack|Skill'`: listed, kept apart from another person, undone once, tried again after a failure, recorded.
- `go test ./internal/connectors ./internal/schedules -run TakenBack`: each way back, and one that changed since is left.
- `web/app/test/doneWords.test.ts`: what is shown where.

Provisional: Google keeps a deleted event for a while as cancelled, and bringing one back is tried on the stand-in only.
