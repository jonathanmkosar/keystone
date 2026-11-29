# 0952. The tune is made in the browser, woken only by the send or the speaker, and a hidden page silences it for the rest of the wait

November 29, 2026 · decided in P10-12

## The question

How is the tune played so that it never starts by surprise, never plays in a background tab, and stays in step with the lit words?

## The decision

- **Web Audio, nothing fetched.** `web/app/src/waitSound.ts` makes each note from a triangle wave with a quieter sine an octave up and a short envelope, and the sleigh bells from a tenth of a second of noise it fills itself, through a high-pass filter.
- **One AudioContext for the page, made or resumed only in a gesture**: `wakeWaitSound()` in the composer's send (the button or Enter), and the speaker button. A page that loads in the middle of a turn has had no gesture and stays silent. The send makes the context only when the person has the tune on, or when the settings are not read yet; making it plays nothing.
- **Whether it may play** is one function, `soundMayPlay`: the setting on, a song being sung, a gesture had, the page not hidden during this wait, and still waiting.
- **A hidden page stops the tune for the rest of that wait**, and it does not come back when the page is shown again. The song's words go on.
- **In step**: the clock is the time since the wait began. Each line is scheduled on the AudioContext when the clock reaches it, from the beat it is at, so a tune turned on halfway through a line joins in step, and a frame's lateness at a line's start is forgiven by 0.15 seconds.

## Why

- Browsers allow sound only after a gesture; holding Keystone to the same rule means it can never start on a page load, whatever a browser allows.
- A tune that resumed by itself when a tab came back would start without anything the person did, which the item rules out. Silence until the next wait is the safe side.
- Scheduling a line at a time keeps the audio clock and the screen's clock from drifting apart for more than a line.

## What it costs

- Someone who switches tabs during a long wait comes back to the song without its tune until the next wait.
- A turn started some other way than the composer (Stronger, a research card) has no send gesture, and plays no tune unless the speaker button is pressed.
