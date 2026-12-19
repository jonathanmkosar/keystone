# 1039. Calls with no chat are always sensitive, and have a guard package of their own

December 19, 2026 · decided in P22-03

## The question

Version five has Keystone read a person's mail and calendar and write a brief with no chat open. Until now every model call but a decision call hung off a chat's turn, and the chat said whether the call was sensitive. P6-10 added the first call with no chat, a memory page written again, with its routing inside `internal/turn`. Where does the rule for such calls live, and who decides whether one is sensitive?

## The decision

**A package of its own, `internal/aside`, with `Choose` and `Run`,** in the shape of `internal/decision`.

**No caller says whether a call is sensitive. Every one is.** `Choose` plans with the sensitive mark set, and `Run` refuses a model that is not local or trusted, a second time.

**The package is a guard of fixed rule 3 and reads no setting.** The rules and the names are arguments.

**Two new kinds of task, `sort` and `brief`, each with a rule setting.** The kind `memory` is a call with no chat too, when a page is written again.

**When the rule, the person's default and the fallback chain are all hosted, each usable model is asked by name.**

## Why

- A mark the caller sets is a mark a caller can forget. Mail is private by its nature, and the sorter cannot know a message is harmless before a model has read it.
- The check that a guard reads no setting only means something for a package small enough to read. `internal/turn` is not.
- The decision package already showed the shape works: choose by `routing.Plan`, refuse again in the call, record all three ways.
- Trying each model by name means a person with one local model does not have to find a setting before their mail is sorted. It cannot widen anything: every model asked goes through the same sensitive plan.
- Separate kinds let the usage report say what sorting and briefs cost, and let the person name a small model for one and a large one for the other.

## What it costs

- **A person with only hosted models gets no sorting and no brief.** That is fixed rule 3, said early: the screens that offer these must say a local or trusted model is needed.
- **A harmless call is held to local models too.** There is no way to mark one as fine for a hosted model, by design.
- **Two ways record a call with no chat today.** The page rewrite is routed by this package and recorded by the turn runner; the callers to come use `Run`. Both write the same three records.
- **`Run` has no fallback inside it.** It calls the one model it is given. A caller that wants the next model of the route calls again.
