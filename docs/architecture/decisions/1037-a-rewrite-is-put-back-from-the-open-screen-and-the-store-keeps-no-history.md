# 1037. A rewrite is put back from the open screen, and the store keeps no history

December 19, 2026 · decided in P6-10, its second pass

## The question

A page changed by asking is written again whole by a model (decision 1034). The model may alter more than was asked: in the first trial the stand-in's answer replaced the title, the opening line and every word. The person needs a way back. Where is the page as it was kept?

## The decision

**The open screen holds it.** Before the call, the screen keeps the page's title, opening line and words. After the rewrite it says which of the three were altered and offers **Put it back**, which saves the held page through the same route a change by hand uses.

**The offer ends when the screen is left or the page is changed again.** The store keeps one copy of a page, as before.

## Why

- The moment a person wants the old page is the moment they read the new one. The screen is open then.
- History in the store is a larger thing: a table, a limit on how much is kept, a screen to read it, and for sensitive pages more copies of private words to keep safe and to remove when a page is removed. None of that is needed to undo the last rewrite.
- Putting back through the page's own route means the old page is held to the same limits and written to the audit log as any change is.

## What it costs

- **Leave the screen and the old page is gone.** A person who notices a bad rewrite the next day types it right by hand.
- **Only the last rewrite is put back.** Two rewrites in a row keep the page as it was before the second.
- **The app on the phone needs the same** in its own repo.
