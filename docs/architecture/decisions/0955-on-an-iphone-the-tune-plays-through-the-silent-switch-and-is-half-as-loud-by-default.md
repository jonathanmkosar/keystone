# 0955. On an iPhone the tune plays through the silent switch for someone who turned it on, starts with a silent sample in the gesture, and is half as loud by default

November 29, 2026 · decided in the P10-12 follow-up on the owner's iPhone

## The question

The owner turned the tune on, turned his iPhone's volume up, and heard nothing. What does the page do so that a person who asked for the tune hears it on a phone, without sound for anyone who did not?

## The decision

- **Through the silent switch, only for the tune's own listener.** iOS mutes Web Audio while the ring/silent switch is on silent. Where the browser has `navigator.audioSession` (Safari 16.4 and later), the page sets its `type` to `"playback"`, which plays through the switch, at three moments only: the send, when the person's `interface.wait_sound` is known to be on (and the style is songs and the volume above 0); the speaker button turned on; and a voice starting, which happens only for someone with the tune on. Turning the speaker off sets it back to `"auto"`. Someone who has not turned the tune on never has the session changed. `audioSessionType` in `src/waiting.ts` is the rule; `setPlayback` in `src/waitSound.ts` applies it, feature-detected and inside a `try`.
- **A silent sample inside the gesture.** iOS unlocks a page's sound for a sound started in the gesture itself, not for an AudioContext merely made or resumed there. `wakeSound` now starts a one-sample silent buffer right after making or resuming the context, in the send or the speaker's press. Nothing audible plays.
- **A held-back context is asked again.** A context iOS keeps `"suspended"` or `"interrupted"` (a call, another app) is asked to resume at each word, which costs nothing, and the voice starts once it runs.
- **Louder by default.** The master gain is `voiceGain(volume)`, the volume times 0.8, where it was times 0.35, and `interface.wait_volume` defaults to 0.5, where it was 0.25. A note's top is then about 0.45 of full scale (a bell voice is a triangle and a sine a quarter as loud, about 1.25 at the envelope's 0.9), where it was about 0.1; at volume 1 it is 0.9, still under full scale. The setting's description says so.

## Why

- The owner turned the tune on himself; a silent switch that silences what he asked for is the surprise, not the sound.
- The old default, a peak near 0.1, is close to inaudible on a phone's speaker, which is what he heard. Half the range is clearly heard and still gentle, and the setting goes down to 0.
- `"playback"` is the one session type that plays through the switch. `"ambient"` would mix with other audio but obeys the switch, which is the problem.

## What it costs

- With the tune on, an iPhone plays it even on silent, and `"playback"` pauses other audio (a podcast) while the tune plays, as a video would. Turning the speaker off gives both back.
- Someone who had the tune on at the old default hears it louder. The setting is theirs to turn down.
- Browsers without `navigator.audioSession` are unchanged: an iPhone before Safari 16.4 stays muted on silent.
- None of this has been heard on a real iPhone: the page was checked in the desktop app's browser pane, with `navigator.audioSession` stood in by a script, to set `"playback"` on a send with the tune on, `"auto"` on muting, and to leave it alone with the tune off.
