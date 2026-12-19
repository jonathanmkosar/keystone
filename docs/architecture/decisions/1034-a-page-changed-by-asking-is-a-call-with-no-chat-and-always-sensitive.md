# 1034. A page changed by asking is a call with no chat, and always sensitive

December 19, 2026 · decided in P6-10

## The question

The owner's reference for memory has one field under a page: say what to change, and the page is changed. In Keystone that is a model call made from a screen, with no chat and no turn behind it. Every other such call hangs off a chat, whose record says whether it was ever sent sensitive content. What may this call be sent to, how is it recorded, and how is the model's answer trusted with a page?

## The decision

**The call is always sensitive.** It is routed as a call of the kind `memory` with the sensitive mark set, whatever the page's space is labelled, so only a model that is local or trusted is in its route. With none, nothing is sent and the person is told why. This is what the plan says of every call with no chat (version five, decision 8 of its list).

**It is routed and recorded by the machinery a turn uses**: `routing.Plan`, a sensitive chain, the gates, `Runner.call` with its two audit entries, and a usage record of the kind `memory`. The new part is `routedAside` in `internal/turn`, which is `routed` with no chat to read and the mark fixed.

**The model writes the whole page again, under three marks**: `TITLE:`, `SUMMARY:`, `BODY:`. Not JSON, and not a list of edits.

**An answer that does not read as a page changes nothing.** Nor does a page that breaks the limits a typed change is held to.

**The sentence is not kept** outside the audit log.

## Why

- A page of memory is about the person, and its space's label says only what the person has marked so far. Everything brought in from an export lands in normal spaces. Treating the call by the label would send a page about a person's family to a hosted model the day one is added to the registry. Always sensitive costs nothing on an install with a local model, and is the plan's own rule.
- Reusing the turn's call keeps one way a model is called and recorded (fixed rule 4), and one place the monthly cap is asked.
- Small local models write plain marked text more reliably than JSON: a Markdown body inside a JSON string needs every line end and quotation mark escaped, and one miss loses the page. Three marks at the start of a line have nothing to escape.
- The whole page again, rather than edits, is one thing to check and one thing to save, and it is what `ChangePage` already takes.
- Refusing an answer that is no page is the safe failure. The page is the person's; a model that rambles must not empty it.

## What it costs

- **A person with only hosted models that are not trusted cannot use the box.** They are told to add a local model or mark one trusted, and can still change the page by hand.
- **The model may change more than was asked.** The prompt tells it not to, and the page's revision moves, but nothing shows the person what differed. A view of what changed, with a way back, is not built.
- **`routedAside` is in `internal/turn`, ahead of P22-03's package.** P22-03 lifts it out, and adds it to the guards `verify` names for fixed rule 3. Until then it is guarded by `routing.Plan` and the sensitive chain, which are guards already, and by its own test.
- A long page costs a long answer: the model writes all of it to change one line.
