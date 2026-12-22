# 1086. A request refused for thinking that no longer fits is sent once more without it

December 21, 2026 · models lane, P3-04

## The question

The current Claude models tie each thinking block to everything before it: the system blocks, the tools and the earlier messages. When any of that has changed since the block was written, Claude Opus 5.6 and Claude Sonnet 5.6 refuse the whole request, and Claude Haiku 5.5 may. Keystone changes it as a matter of course: a tool is loaded partway through a turn, a memory is recalled, the oldest turns no longer fit the window. A chat with one of these models would stop with an error, and every later message in it too.

## The decision

- **The adapter recognises that one refusal**, by the sentence the API's documentation says to match, "The block is bound to a different conversation", and by nothing else of the message.
- **It sends the request once more, at once**, with `thinking.block_binding.prefix_mismatch_behavior` set to `drop_block` and the beta header `thinking-binding-controls-2026-08-01`. The API then leaves out the blocks that no longer fit and keeps the ones that do. It is not one of the retries `anthropic.max_retries` counts. Refused again, the error is passed on as before.
- **A request that says nothing about thinking says adaptive the second time**, which the API requires beside the setting, and which these models do anyway.
- **A token count does the same**, since the API can refuse a count for the same reason.
- **The header and the sentence are constants**, not settings: they are parts of the API's format that this code is written against, and changing one alone would only break it.

## Why not another way

- **Asking for the drop on every request.** The API's documentation advises against it, a gateway or an older model may not know the setting, and every request would carry a beta header. As it is, a request that is not refused is the same bytes as before.
- **Never sending thinking back.** Simple, but the model would lose its reasoning between the steps of one turn, where it matters most.
- **Never changing the system blocks or the tools of a chat.** This is what the documentation recommends in the long run. It means sending new instructions and loaded tools as messages at the end, a change to the context builder and to every adapter.

## What it costs

A chat whose beginning keeps changing has one refused request before each reply, which is not billed but takes a moment. The dropped reasoning is gone for that request, and the provider's cache is lost from the first dropped block on. A chat's steps are not told of the drop.

Tested against hand-written exchanges made from the documentation. The live check needs the owner's key.
