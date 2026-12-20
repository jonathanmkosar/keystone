# 1068. Interrupting stops the voice and not the turn, and the reply's own echo is told from the person by its words

December 20, 2026 · decided in P10-02

## The question

The item asks that a spoken reply can be interrupted by tapping or by speaking. Interrupting by speaking means listening while the device speaks, and the microphone then hears the reply itself. What does an interruption stop, and how is the person told from the echo?

## The decision

- **An interruption stops the voice at once, and the rest of that reply is not spoken.** The turn goes on: its words keep arriving on the screen, its tools keep running, and only the composer's Stop button stops it, as always. Voice mode then listens, and what the person says is sent when the turn has ended.
- **By the control**: the round control, while a reply is awaited or spoken.
- **By speaking** (`voice.mode_interrupt`, on): while it speaks, a second use of the recognizer is open. What it hears is compared with the last two pieces the voice said: when six in ten of the heard words are words just spoken, it is the echo, and is dropped. Otherwise two words or more, or a bare "stop", "wait" or "hold on", interrupt. The words that interrupted are the start of the next message, except a bare "stop", which only stops the voice.
- **A browser that cannot speak while it listens.** When the voice has not said it started within `voice.mode_start_wait` (4s) while the recognizer is open, the recognizer is closed, the piece is said again, and for the rest of that voice mode the page speaks without listening: only the control interrupts. When the voice does not start even then, the reply stays on the screen unspoken and the panel says so.
- **Pieces are short.** A reply is spoken sentence by sentence as it arrives, at most 220 characters at one go where a sentence ends that soon, so the first words are spoken while the rest is still being written and an interruption is quick. Marks are not read aloud, and a block of code is said as "Code, shown on the screen."

## Why

- Stopping a turn is not undone: an agent in the middle of an errand would lose its work to a cough. Stopping a voice costs nothing.
- The browser gives no echo cancelling to its recognizer that a page can count on, and no audio to compare. The words are all the page has, and they are enough to tell a reply repeated back from a new sentence.
- The fallback is found by behaviour, not by the browser's name, so it holds for browsers not yet met.

## What it costs

- With loud speakers and a reply misheard badly enough, the echo can still interrupt. `voice.mode_interrupt` off closes the microphone while the voice speaks.
- A person who repeats the reply's own words back to it is taken for the echo.
- On a browser that sounds a tone each time recognition starts, the tone sounds when a reply begins to be spoken.
- None of this was heard by a person. Whether a phone speaks while it listens is the first thing to try with a microphone.
