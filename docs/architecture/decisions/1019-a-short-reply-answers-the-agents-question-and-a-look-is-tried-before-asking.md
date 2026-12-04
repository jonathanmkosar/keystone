# 1019. A short reply answers the agent's question, and a look that changes nothing is tried before asking

December 3, 2026 · decided while looking at a shared chat with the owner

## The question

In a shared chat the owner asked "What are all airlines flights that are made?" The agent asked whether he meant flight confirmations in his Gmail. He answered "In mail email". The agent said the message looked cut off and asked again, instead of searching his mail. The paragraph from decision 0894 told it to ask and end its turn whenever it could not tell what the person wanted. Nothing in it said that a rough reply to its own question is the answer, or that a search which changes nothing is cheap enough to try. Dictated, terse messages kept turning into more questions.

## The decision

The default of `agents.ask_when_unsure_text` keeps its first two sentences ("When a step fails twice, or you truly cannot tell what the person wants ... then end your turn. Do not keep trying, and do not use a tool to ask.") and replaces the last one with two:

"A short or rough message right after your question is their answer: go on with the task. When the likeliest reading needs only a look that changes nothing, such as searching their mail or reading their calendar, do it and say what you took them to mean, rather than asking."

It is still one paragraph in one setting, sent the same way and switched off the same way (decision 0894 is otherwise unchanged).

## Why

- Asking costs the person a turn. A look that only reads costs a tool call and is easy to correct ("I took that to mean flight confirmations in your Gmail").
- Anything that changes something (sending, booking, editing an event) still goes through approvals, so "try the likeliest reading" does not reach those.
- A person who changed this setting keeps their own words. Only the default changes.

## What it costs

- The start of every call that offers tools changes once, so a provider's cache is rebuilt once.
- An agent may now search on a wrong guess. It says what it took the person to mean, so the correction is one short message.
- Whether a model follows the words is up to the model. The owner's next chats are the check.
