# 0892. A tool may say one call only reads, and the browser looks twice

November 29, 2026 · decided in P10-11

## The question

`tools.Run` runs a tool that is not read-only only with an approval that covers the call (`approval.CheckCall`, the registry's guard of fixed rule 2). A browsing call has no approval: `Decide` runs it as one that reads. How does it get through `Run` without loosening the guard, and what if the page changes between the turn's decision and the click?

## The decision

**`tools.Tool.ReadsOnly func(Input) bool`**, beside `ReachesOthers`: the tool's own code says one call only reads. `Run` passes `t.ReadOnly || t.ReadsOnly(call)` to `approval.CheckCall`, still `&& !others`, so a call that reaches other people never runs as one that reads. `CheckCall` is unchanged. Nil means no call does; the hook must answer false for a call it cannot tell.

**The browser's hook answers true only for a call the turn noted as browsing**: `browser.LookForCall` judges the call and notes the answer by tenant, chat and call id; `ReadsOnly` reads the note. A call nobody judged (a test, a check, a caller that does not ask) needs an approval, as before.

**The tool looks again before it acts**, inside the person's browser lock: it takes the note, reads the element as the browser describes it now and judges it with the same words and name; for typing it judges the field again as it has the focus. A noted call that no longer browses is refused with the reason, and nothing is touched. P10-09's check that the page is still on the site the call was decided for stays first.

## Why

- The tool's `ReadOnly` flag is already a claim of the tool's own code that `Run` trusts; a per-call claim of the same code is the same trust, narrower. Neither can come from the model or a page.
- Two looks, as P10-09's decided site has two: the turn's, which decides whether to ask, and the tool's, where the click is made. A page whose script swaps a Search button for a Buy button between the two is caught by the second.

## What it costs

- A page that changes the element in the milliseconds between the second look and the click is not caught; off a signed-in site it can spend nothing (the guard refuses payment fields), and on one it can send nothing to the site (decision 0893).
- The note lives in memory: a restart re-decides the step, as it does for P10-09's decided site.
