# 0956. A new word or line of the waiting line never fades in from nothing

November 29, 2026 · decided in the P10-12 follow-up on the owner's iPhone

## The question

On the owner's iPhone, with a thinking model, the turning mark at the reply's foot showed with nothing beside it while the thinking box said "Thinking". The box's caret and the mark at the foot are drawn together only when `waitsAtFoot` holds, so the waiting line was being drawn; a stand-in thinking stream through the real Chat Completions adapter, in the browser pane at 390 pixels, drew it with its lyric and speaker. What in the line could leave it unseen?

## The decision

A new word or line comes up from opacity 0.4, not 0 (`@keyframes wait-in` in `src/wait.css`), and a test in `test/waiting.test.ts` holds the fade's first frame to 0.3 or more. The fade is a nicety; the words must be readable whether or not the browser advances it.

## Why

- Every rotating word, and every line of a song, is a new element that fades in again; the line's first frame was opacity 0. In the browser pane, while the page was not in front, the line's opacity was under 0.5 in 60 percent of samples taken every 20 milliseconds and held at 0.44 for 300 milliseconds at a time. A browser that does not advance the fade, for any reason, leaves a line that starts at 0 unseen; one that starts at 0.4 is dim at worst.
- The reply is also drawn again as a new element about 30 milliseconds after the send, when the person's message reaches the record and the reply's key goes from `rsaid` to the message's id (`layout.ts`), so the first line's fade starts twice. That costs 30 milliseconds of the song and was left alone: keeping the wait across it was tried and dropped, since the new element fades in again whatever its clock, and the reply's key is used by the outline and Find (P10-15).

## What it costs

- The fade is less of a fade: a word comes up from 40 percent rather than from nothing.
- Whether this is what the owner's iPhone did is not proven: no WebKit browser was at hand, and a real iPhone and the real model's stream were not tried. The speaker button, which the owner did not see either, is drawn with every song and has no fade, so its absence is not explained by the fade; only the words path (no song: the style, the season, the admin's switch, or settings not read) draws no speaker.
