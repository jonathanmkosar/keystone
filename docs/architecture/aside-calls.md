# Calls with no chat

A call with no chat (P22-03) is a model call Keystone makes on a person's behalf outside any conversation: sorting a message that came in, writing a brief, writing a memory page again when asked. `internal/aside` chooses where such a call may go and makes it with its record. Decision [1039](decisions/1039-calls-with-no-chat-are-always-sensitive-and-have-a-guard-package-of-their-own.md) has the choices.

## Always sensitive

A chat's history says what a call from it may hold, and a chat that was sent sensitive content is held to local and trusted models from then on. A call with no chat has no such history, and what these calls read is a person's mail, calendar and memory. So nothing in this package takes a mark that says a call is not sensitive:

- `aside.Choose` asks `routing.Plan` with the sensitive mark set. The route holds only models that are local or trusted.
- `aside.Run` refuses a model that is neither, a second time, whatever chose it and whatever the settings say. The refusal is recorded and nothing is sent.

The package is a guard of fixed rule 3. It imports neither the settings registry nor the tenant settings: the rules, the names, the gate and the estimate are arguments, and the `fixed rules` check in `verify` fails if that changes.

## The kinds

| Kind | What it is | Its rule |
| --- | --- | --- |
| `sort` | Sorting one thing that came in, such as a message. | `routing.sort_model` |
| `brief` | Writing a brief. | `routing.brief_model` |
| `memory` | A memory page written again by asking (P6-10). The memory pass after a turn is this kind too, and hangs off its chat. | `routing.memory_model` |

`aside.Kinds` lists them. A chat's reply, its title and its summary are not calls with no chat, and `Choose` and `Run` refuse them; an embedding and a decision have callers of their own ([embeddings.md](embeddings.md), [decision-calls.md](decision-calls.md)).

## Choosing

    route, err := aside.Choose(routing.KindSort, rules, defaultModel, usable)

The order is the kind's rule model, then the model the caller names first (the person's default for chats), then the fallback chain. When none of those may take the call, the same is asked of each usable model by name, so a person whose default is hosted and who has one local model still gets an answer. An embedding model and a decision model are never chosen.

`ErrNoModel` means no model may take the call. When a model the person has was kept out for being hosted, `routing.ErrSensitive` is wrapped too, so the caller can say that a local or trusted model is what is missing.

## Making the call

    resp, err := aside.Run(ctx, store, aside.Opened{Model: m, Provider: p, Secrets: secrets},
        aside.Call{RequestID: id, Actor: actor, Kind: routing.KindSort, Request: req},
        aside.Options{Gate: gate, Estimate: estimate})

`Run` records a call as fixed rule 4 asks: a started entry in the audit log before anything is sent, an end entry with what came back, and a usage record of the call's kind. A call that was refused or failed has all three, as one that was answered has.

| What happens | Recorded as | Sent |
| --- | --- | --- |
| The model answers | ok | yes |
| The model is not local or trusted | refused | no |
| The gate says no, as the monthly cap does | refused | no |
| The request does not fit the model, or would pass the spend cap | refused | yes, and the adapter refused it |
| The endpoint fails, or the call is stopped | error | yes |
| The request is not valid, names another model, has no provider, or is not one of the kinds | not a call: nothing recorded | no |

A local model costs nothing. A call whose endpoint gave no count is counted by `Options.Estimate` and marked estimated. A call that cannot be recorded is not made, and an answer whose end could not be recorded is not returned.

The call is one request and one reply, with no tools and no stream to a screen. The opening of the model, the monthly cap as the gate and the estimate are the caller's, as they are for decision calls.

## Who calls it

- `internal/turn`, for a memory page written again by asking: `routedAside` plans its route with `aside.Choose`. Its call is still made and recorded by the turn runner, which already writes the same three records for every model call of the server.
- The sorting of mail (P22-10, P22-11) and the brief (P22-13) will choose with `Choose` and call with `Run`. Neither is built.

## Settings

In `settings/models.json`.

| Key | Default | Scope | Meaning |
| --- | --- | --- | --- |
| `routing.sort_model` | empty | tenant | The model that sorts what comes in. |
| `routing.brief_model` | empty | tenant | The model that writes a brief. |

Whatever either names, the call goes only to a model that is local or trusted.

## Checked by

- `go test ./internal/aside`: for each kind, a route whose rule, default and first fallback are hosted holds only the trusted and local models after them; a hosted default with no rule gets the first local or trusted model by name; a person with only hosted models gets none, with the reason; a chat's kinds are refused. Seven calls, answered, refused and failed, each leave a started entry, an end entry and a usage record of their kind, and the hosted model is never called. Five requests that are no call leave nothing.
- `go test ./internal/turn`, `TestAPageChangeGoesOnlyToALocalOrTrustedModel`: with only a hosted model a page is not rewritten and nothing is sent; with a local one added, the local one is asked.
- `fixed rules` in `verify`: `internal/aside` is a guard of the sensitive content rule and reads no setting.

## Not here yet

- **A standing check of its own in `verify`,** as decision calls have: a hosted model that would see a marker word if the guard failed. It comes with the first caller that sorts real content (P22-10).
- **The page rewrite's call through `Run`.** It is routed here and recorded by the turn runner.
- **Tools.** A call with no chat has none. A brief that needs to look something up is a later question.

## From the server's own work

`turn.Runner.Aside` (`internal/turn/aside.go`) is the way the rest of the server makes such a call: it chooses the route as `aside.Choose` does, with the person's rules and registry, makes the call through the same chain, cap and records as a chat's, and gives the answer or an error in plain words. The fact ledger uses it (P22-06), and the quick pass and the brief will.
