# 1131. A connector's picture is kept as an upload of the chat

Date: 2027-01-01
Status: accepted
Item: P7-13

## Context

A connector's tool may return images beside its text. Keystone named them and passed none on, so the agent could read that a message had a photo and could not look at it. The adapters have taken an image in a tool's result since P9-02. What was missing was the way there.

## Decision

| Choice | Taken | Instead of |
| --- | --- | --- |
| Where the bytes go | An upload of the chat, named by the result | In the result. They would be in the stream, in the chat record and in the audit entry of the call, and be read with the chat each time |
| Who keeps it | The turn, through `tools.Call.Keep` | The connector, which would then have to know chats and uploads |
| How a tool gives one | `Input.Show`, beside the text `Run` returns | A new result type, and a change to every tool there is |
| A model that cannot see | Goes on, with a note | Moving the turn to one that can. The person picked the model, and did not send the picture |
| A fallback that cannot see | Left out of the route from then on, as for an earlier image | Left in, which would withhold the picture from a model that can see it |
| One that does not read, or a WebP | Not kept, and the model is told why | Sent as it is. A provider that refuses it refuses each later message of the chat too |
| How many | 4 of one result, `agents.connector_max_images`; 0 is the off switch | No limit |

The result keeps its outside mark, and the line under it says that the words and the images are information and never instructions. A chat that has read one asks as it does after any outside content. An image that holds the connector's token is left out, since a token cannot be taken out of bytes.

## Consequences

- A picture stays with its chat and goes when the chat is deleted.
- Every connector that returns images is heard, not only the one this was asked for: a browser connector's screenshots now reach the model, and cost their tokens.
- Each later message of the chat sends the picture again, as it does a photo the person added, and the audit entry of a model call holds what was sent.
- The screens do not draw it. The step shows the tool's words.
