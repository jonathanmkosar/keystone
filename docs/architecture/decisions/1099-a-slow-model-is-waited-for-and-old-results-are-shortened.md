# 1099. A slow model is waited for, and old results are shortened

December 23, 2026 · agents lane, found in the owner's use

## The question

A chat that drove a browser stopped answering. Every page the browser read stayed in the chat whole, so a call had grown to about 45,000 tokens. The local model needed about two and a half minutes to read that much. Keystone waited two minutes for an answer to begin, gave up and sent the same call again, three times, and the model began reading from the first token each time. What should give?

## The decision

- **The wait is ten minutes,** for an answer to begin and between two pieces of one, on a Chat Completions endpoint.
- **A call that runs out of that wait is not sent again.** An endpoint that is busy, refuses for now or cannot be reached is still tried again.
- **A tool result from an earlier message is sent as its first 4,000 characters,** with a line that says it was shortened and that the tool can be called again (`chats.context_earlier_result_max_chars`). The current message's results are whole.
- **A skill's instructions are never shortened.** They hold for the rest of the chat.
- **A summary of older turns has five minutes,** where it had one. It runs beside the reply, on the same model, and never finished in one.

## Why

- The owner's word is to err on the side of generous limits. A person can press Stop. A limit that is too short cannot be got past at all.
- A page read some messages ago is rarely needed whole, and it is likely out of date.
- An earlier turn is cut the same way on every call, and the current one is not touched, so what a provider has cached stays good within a turn.

## What it costs

- An endpoint that has hung is noticed after ten minutes, not two. The person sees it working until then.
- The first call after a turn with a long result reads that turn again, shorter.
- A question about the end of an old page makes the model open it again.
- Results within one message are still whole. A single message that reads many long pages can still grow large.
