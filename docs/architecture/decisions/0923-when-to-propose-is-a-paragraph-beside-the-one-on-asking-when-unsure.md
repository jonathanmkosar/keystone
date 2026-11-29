# 0923. When to propose research is a paragraph of its own, right after the one on asking when unsure

November 29, 2026 · decided in P8-08

## The question

"The agent is told, in the standing instructions, to propose research when a few searches have not answered the question and it would need many more sources." P10-11 added `agents.ask_when_unsure_text` to the standing instructions of every call that offers tools. Should the research instruction join that paragraph, the tool's description, or be a setting of its own, and where does it go?

## The decision

- **A setting of its own, `agents.propose_research_text`** (person scope), beside `agents.ask_when_unsure_text` in `settings/agents.json`. Empty sends none.
- **Added only to a call that offers `propose_research`**, after the tool list is settled (the tool left out where no one can answer its card, decision 0922), as a paragraph right after the ask-when-unsure paragraph (`withProposing`, beside `withAsking` in `internal/turn`). A call without the tool is unchanged, so its start stays the same.
- **The load test's fast path adds it the same way**, when its template's tools hold `propose_research`, so its rows still match a real turn's.
- **The tool's description says what the tool does**; the paragraph says when to use it, and to propose at most once a reply.

## Why

- **The two paragraphs answer different questions** (what to do when stuck; when the question is bigger than the tools at hand) and may be changed or emptied apart.
- **Only when the tool is offered**: telling a model about a tool it cannot call invites a call that is refused; and a research task's own chat, or a sub-agent's, must not be told to propose research.
- **A setting**, since the words and the "few searches" in them are what an owner would tune after seeing real proposals.

## What it costs

- One more paragraph in the standing instructions of every ordinary chat call on a server with research, a few dozen tokens, in the cached start.
