# 0950. The waiting line shows until the first words or a tool, and the thinking box gives up its mark meanwhile

November 29, 2026 · decided in P10-12

## The question

The item says the line beside the turning mark sings or rotates "while a reply has no words yet". Before this item that line said "Thinking" only while a reply was empty. With a real model a thinking step arrives within a second, the mark moves onto the thinking box's line, and the song would last a second. When does the waiting line show?

## The decision

- **While the reply has no text, and either nothing has come or every step so far is thinking and the last is still running** (`waitsAtFoot` in `web/app/src/waiting.ts`). The mark stays at the reply's foot with the waiting line; the thinking box above keeps its own "Thinking" line, with its caret and without the mark, so the mark is in one place.
- **It ends** when the first words arrive, when a tool call starts (its line says what it is doing, and an approval may be waiting), when the thinking ends, or when the turn ends. Then the reply is drawn as before this item.

## Why

- The owner's "Thinking" is mostly the thinking box's: that is what he waits on with a model that thinks.
- A tool's line carries information the song would hide, and an approval card must never sit behind a song.
- Keeping the mark at the foot through the thinking keeps one element, so the clock, the tune and the speaker button are not interrupted when the thinking step arrives.

## What it costs

- While the model thinks, the mark is not on the thinking box's line, which the owner asked for on November 27 ("spin graphic while thinking and not up top"). It is back there as soon as the wait ends. The owner's look decides whether to keep this; the other choice is to sing only in an empty reply.
