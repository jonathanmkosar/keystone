# 0802. The card stands in place of the reply, and Just answer is a branch beside it

November 28, 2026 · decided in P8-07

## The question

When the verdict sorts a message as research with enough confidence, "the turn shows the card instead of answering". A turn writes the person's message and a reply; what is the turn's reply then, and how is "Just answer" written into the chat's record?

## The decision

- **The turn writes a reply of Keystone's own words**, `turn.CardText`, with no model call, and ends as done. The chat screen draws the card in its place; any other client, and a later model call on that branch, reads the words, which say research was suggested and that nothing more starts without an answer.
- **The card waits after the turn ends.** The turn does not wait for the plan: the plan is a turn of the task's own chat, made at once, and the card shows "Making a plan first" until it is read. Start research and Edit plan are offered once it is; Just answer at any time.
- **Just answer, for a card in place of the reply, is a retry of the card's message** (`turn.SendBody.RetryOf`), sent by the answer route under its own request id and named in its reply, so the screen follows it. The answer is a branch beside the card in the message tree (decision 0020). A retry asks no kind.
- **For a card opened below a reply** ("Research this instead"), Just answer sends nothing: the reply is there.

## Why

- **A turn that waits for a card would hold the chat's queue** behind a person who may never answer, and a turn that ends with no reply would leave the person's message hanging in the record.
- **A retry is the record's own way of a second reply** to one message. The card stays in the history, its answer kept on its task and its verdict.

## What it costs

- After Just answer the card is on the branch the person stepped off; the arrows beside the reply bring it back, answered.
- A chat whose first message got the card has no title until a reply is written, since the title is made from a reply.
