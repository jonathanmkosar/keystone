# 0894. The agent asks a plain question when a step fails twice, from a paragraph of the standing instructions

November 29, 2026 · decided in P10-11

## The question

The owner: "I'd rather you come back and say this doesn't make sense, I need to ask you a clarifying question because I tried it and it didn't work out." Where does that instruction go, and how is it switched off?

## The decision

**A setting of its own, `agents.ask_when_unsure_text`** (person scope), added as a paragraph to the standing instructions of every call that offers tools, after the instructions on charts and the recall rule (`withAsking` in `internal/turn/browsefree.go`). Empty sends none. The load test's fast path adds it the same way, so its rows still match a real turn's.

Its words, as shipped: "When a step fails twice, or you cannot tell what the person wants (which of two places, which dates, which account), stop and ask them one plain question in the chat, then end your turn. Do not keep trying, and do not use a tool to ask. Their answer goes on with the task."

**A question is a plain reply**: the turn ends as done, and the person's answer is the next turn of the same chat. No card, no new event.

## Why

- It is about every tool step, not the browser alone, and it is a rule, which goes where the standing instructions are (as decision 0214 put the search-first rule).
- A setting of its own, rather than words added to `chats.context_system_text`, reaches a person who changed their standing text, and can be worded or emptied by itself.
- Only a call that offers tools gets it: a call with none has no step to fail, and its start stays the same bytes, so a provider's cache is kept.

## What it costs

- A call whose tools change between steps (a connector offered on one and not the next) changes its start once.
- Whether a model follows it is the model's; the proof with the fake model shows only that a turn can end with a question and no card. The owner's live check shows the rest.
