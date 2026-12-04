# 1019. A short reply answers the agent's question, and a look that changes nothing is tried before asking

December 3, 2026 · decided while looking at a shared chat with the owner

## The question

In a shared chat the owner asked "What are all airlines flights that are made?" The agent asked whether he meant flight confirmations in his Gmail. He answered "In mail email". The agent said the message looked cut off and asked again, instead of searching his mail. The paragraph from decision 0894 told it to ask and end its turn whenever it could not tell what the person wanted. Nothing in it said that a rough reply to its own question is the answer, or that a search which changes nothing is cheap enough to try. Dictated, terse messages kept turning into more questions.

## The decision

The default of `agents.ask_when_unsure_text` is now:

"When a step fails twice, stop and ask them one plain question in the chat, then end your turn. Do not keep trying, and do not use a tool to ask. Otherwise, before you ask, look: if searching their mail or reading their calendar could tell you which one they mean, do that first. A short or rough message right after you asked a question or offered to do something is their answer, even if it looks cut off. It may be dictated and misheard, so read odd or doubled words by sound and by what you just said. When the likeliest reading needs only a look that changes nothing, do it and say in one line what you took them to mean. Ask only when the answer would change what you do and no look can tell you; then ask one plain question that offers your best guess, and end your turn."

It is still one paragraph in one setting, sent the same way and switched off the same way (decision 0894 is otherwise unchanged). It keeps its opening words, which the research test finds it by.

The first wording of this decision only took a reply to a question as the answer and tried read-only looks. A research pass on how other agent harnesses decide between asking and acting (Claude Code, OpenAI's Codex and GPT-5 guides, Cursor, Gemini, voice assistants, and 2025-2026 benchmarks on clarifying questions) found three gaps, which this wording closes: the chat that started it answered an *offer*, not a question; the old examples (which place, which dates) invited a question that a mail or calendar look could settle; and nothing said a message may be dictated and misheard. A question it does ask now offers its best guess, as the voice assistants' implicit confirmation and Claude Code's ask tool do.

## Why

- Asking costs the person a turn. A look that only reads costs a tool call and is easy to correct ("I took that to mean flight confirmations in your Gmail").
- Anything that changes something (sending, booking, editing an event) still goes through approvals, so "try the likeliest reading" does not reach those.
- A person who changed this setting keeps their own words. Only the default changes.

## What it costs

- The start of every call that offers tools changes once, so a provider's cache is rebuilt once.
- An agent may now search on a wrong guess. It says what it took the person to mean, so the correction is one short message.
- Whether a model follows the words is up to the model. The owner's next chats are the check.
