# Steering: a message sent while it works

Files: `internal/turn/steer.go`, with a few lines each in `runner.go`, `tools.go`, `approvals.go`, `review.go`, `mandate.go`, `memory.go` and `handlers.go`. Decision [1095](decisions/1095-a-message-sent-while-it-works-joins-at-the-next-step.md).

## What a message does

| `how` | What happens |
| --- | --- |
| `join` | It is put in the chat under the last thing the turn wrote, where the next step begins, and is in the next model call. |
| `after` | It is answered in a turn of its own once this one ends. |
| `stop` | The turn is stopped, and it is answered next. |

With no `how`, the person's `chats.message_while_working` says. A message with files, or in a chat research or a wiki job works in, is `after` when it would have been `join`.

## Inside a step

- The tool call that runs is finished.
- A later call of the step that changes something and ran under a standing policy is answered "not run, read their message first". One the person approved on its card runs, and so does one that only reads.
- A card that waits is closed as declined, and the model reads that the person wrote instead.
- When the model's reply is whole and a message waits, the turn goes on and answers it.

## The row

`turn_steers`, in the person's own database: the message as it was sent, `how`, and what became of it.

| `status` | Meaning |
| --- | --- |
| `waiting` | The turn has not read it. It can be sent now or taken back. |
| `joined` | It is a message of the turn (`message_id`). |
| `sent` | It is the message of a turn of its own (`next_turn_id`). |
| `left` | The person stopped the turn: it is in the chat with no reply. |
| `removed` | The person took it back. |

What a turn leaves waiting is settled just before its end event, and once more after it for a message that came between. Of several, the last is the new turn's message and the others stand above it, so one reply answers them all. A start of the server settles what a stop left. At most `chats.turn_queue_max` wait for one turn.

## Routes

| Route | What |
| --- | --- |
| `POST /api/v1/chats/{id}/turns/{turn}/messages` | Sends it. A turn that has ended meanwhile loses nothing: the answer is `sent`, with `next_turn_id`. |
| `POST .../messages/{steer}/now` | Stops the turn and has it answered next. |
| `DELETE .../messages/{steer}` | Takes it back. |

Both of the last answer 409 `not_waiting` once the turn has read it. The turn's stream has a `steer` event when a message is taken and when something becomes of it.

## Whose words they are

A row is only written by the route a signed-in person calls, so `steersIn` is the person's own words. The step review's `person_messages` holds them, in the person's chats and in a background task's own chat, and so does the memory pass. An address in one counts as an address the person gave (decision 1021).

## On the screens

While a reply is being written the composer's button is Stop with an empty box and Send with words in it. The message stands under the reply with a dashed edge and one line, "Joins at the next step", with Send now and Take back, which puts the words in the box again.

## Not built

- The list of what was done and not done after a stop, with how to undo it: phase 23.
