# Voice mode

Files: `web/app/src/voiceMode.ts`, `web/app/src/VoiceControls.tsx`, `web/app/src/heldSpeech.ts`, `web/app/src/voice-mode.css`, `web/app/test/voiceMode.test.ts`

P10-02. A spoken conversation: the person speaks, sees what was heard, the message is sent as an ordinary turn, and the reply is spoken as it arrives. The provider is the browser, on the device first (decision [1065](decisions/1065-voice-modes-provider-is-the-browser-on-the-device-first.md)). Dictation, which fills the box and never sends, is [dictation.md](dictation.md).

## What a person sees

- **The button**, a sound wave after the microphone, in the new chat and in a chat. It starts voice mode and leaves it. In a browser with no speech recognition, or at an address that is not secure, it is dimmed and says why.
- **The panel over the box** while voice mode is on: a round microphone of 56 px, a sentence that says what is happening, the words still being heard, and a cross of 44 px that leaves. Escape in the panel leaves too. The microphone of dictation is put away meanwhile, and a phone's composer stays open.
- **The round control** pauses listening, starts it again, or interrupts the reply.
- Leaving keeps what is in the box. Going to another place leaves voice mode; the new chat's first message takes it along to that chat.

| Phase | What happens | How it ends |
| --- | --- | --- |
| Listening | Heard phrases go in the box. | A pause of `voice.mode_pause` asks the composer to send. While a reply is under way the message waits for it to end. |
| Replying | The message went, and no sentence is whole yet. | The first sentence, or a tap. |
| Speaking | The reply is spoken sentence by sentence. It listens for an interruption. | The reply ends, the person speaks over it, or taps. |
| Paused | The microphone is closed and the sentence says why: the person paused or typed, silence for `voice.mode_idle`, a card waits, the chat is held, an error. | A tap. After a card is answered it goes on by itself. |

## The rules it keeps

- **One way to send.** The machine asks the composer for its own `send()`, the one Enter calls, so a spoken message is recorded, routed and billed as a typed one (fixed rule 4, decision [1067](decisions/1067-a-spoken-message-is-sent-by-the-composers-own-send-and-a-card-is-never-answered-by-voice.md)).
- **A card is never answered by voice.** While one waits, voice mode does not listen, says aloud once that Keystone needs an answer on the screen, and has no way to answer it (fixed rule 2, decision 1067).
- **A held chat is heard on the device or not at all**, and a reply is only ever spoken by a voice the browser marks as on the device (fixed rule 3, decision [1066](decisions/1066-speech-obeys-fixed-rule-three.md)). A recognizer that is not the device's is opened only after the chat's model route has answered that the chat is not held, asked since the turn's last step; no answer counts as held. On a project's page the chat is not made yet, so the project is asked: one with a file marked sensitive counts as held.
- **An interruption stops the voice, not the turn** (decision [1068](decisions/1068-interrupting-stops-the-voice-and-not-the-turn.md)). The reply's own echo is told from the person by its words.

## How it is built

| Part | File | What it does |
| --- | --- | --- |
| The machine | `voiceMode.ts` | `createVoiceMode`: the phases, the pause, the silence limit, the echo, the question whether the chat is held, the cards. `nextChunk` and `speakable` cut a reply into sentences and take its marks out; `pickVoice` picks a voice on the device. No imports: it is given a `Recognizer`, a `Speaker`, a clock, the settings, `ask`, `write`, `send` and `changed`. |
| The screen | `VoiceControls.tsx` | `useVoiceMode` joins the browser's recognizer and `speechSynthesis` to the machine and tells it of the chat's turn, its cards and whether it is held. `VoiceButton` and `VoicePanel`. One machine serves the page. |
| Held or not | `heldSpeech.ts` | `askHeld` asks the model route, or the project (`inProject`) for a chat its page has not made yet; `askOnDevice` asks the browser, `stepsOf` counts a turn's steps. Dictation uses all three. |
| The way in | `Composer.tsx` | The hook, the panel over the box, the button in each row. |

A speech model on the owner's own gateway would be another `Recognizer` and another `Speaker`; neither is built.

## Settings

In `settings/voice.json`, read each time a composer opens. `voice.language` and `voice.interim` are dictation's and serve both.

| Key | Default | Scope | What it does |
| --- | --- | --- | --- |
| `voice.mode` | true | tenant | The button is drawn. |
| `voice.mode_pause` | 1.8s | tenant | The pause that sends. |
| `voice.mode_interrupt` | true | tenant | Speaking over a reply stops the voice. |
| `voice.mode_idle` | 2m | tenant | Silence before it pauses; 0s is no limit. |
| `voice.mode_on_device` | true | tenant | Ask the browser to recognize on the device where it can. A held chat does so whatever this says. |
| `voice.speak_voice` | empty | tenant | The voice by name; empty is the device's own for the language. |
| `voice.speak_rate` | 1 | tenant | The speed, 0.5 to 2. |
| `voice.mode_start_wait` | 4s | install | The wait for the voice to start, for a sent message's turn, and for the server's word on a held chat. |

## Checked by

- `web/app/test/voiceMode.test.ts`, with a fake recognizer, voice, server answer and clock: the round trip, every way it pauses and leaves, both interruptions, the echo, the cards, fixed rule 3, and what is said of a reply.
- The `voice mode` check in `verify`: those tests when Node is present, and always the source: no send, no network call and no answer to a card in its files, nothing imported by the machine, only `chatModel` and `readProject` read for the held chat, one `onSend` in the composer, and the settings.
- In a browser with stand-ins for the recognizer and the voice: journal `docs/journal/2026-12-20-interface-038.md`.

## Not here yet

- Any real sound: no person has spoken to it or heard it.
- A speech model on the owner's gateway.
