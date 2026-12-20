# 1065. Voice mode's provider is the browser, on the device first; a speech model on the owner's gateway is the next one

December 20, 2026 · decided in P10-02

## The question

Voice mode is a spoken conversation: something hears the person and something speaks the reply. The item says the provider is chosen here, local first where possible, and that a paid hosted voice waits on the owner. What hears, what speaks, and where does the sound go?

## What was weighed

| Provider | For | Against |
| --- | --- | --- |
| **The browser's own speech recognition and speech synthesis** | Works today with no key, no model, no route and no package. Dictation already uses the recognizer (decision 0500). Synthesis speaks on the device with the device's own voices. Chrome since 139 can recognize on the device too (`processLocally`), and says whether it can for a language. | Uneven: Firefox has no recognition; in Chrome and Edge, where the on-device recognizer is not installed, the audio goes to the browser maker's service; Safari uses Apple's recognizer, which may or may not stay on the phone and cannot be asked. A phone's browser lets a page speak only once a press has. The voices are the device's, plain beside a hosted voice. |
| **A speech model on the owner's own gateway, through the model seam** (a `transcription` and a `speech` capability, each an entry in the registry, a call of its own as embedding is, decision 0410) | Local on every browser, the phone included; the same voice everywhere; every call recorded with the rest (fixed rule 4); class `local`, so fixed rule 3 is the registry's as it is for text. | Needs a model served on the gateway, and nothing in this repo may ask the gateway whether it serves one. Needs two routes that carry audio, a recording path in the page with its own end-of-speech detection, and a player for streamed audio: several times the work, none of which could be tried here. |
| **A paid hosted voice** (a hosted speech-to-speech or text-to-speech service) | The best voices, the lowest delay, barge-in built in. | Costs money for every minute, sends the person's voice and every reply to a third party, and is behind the owner's gate: not built to. |

## The decision

- **The browser, both ways, on the device first.** Voice mode hears through the browser's recognizer, the one dictation is given, and asks it to recognize on the device wherever the browser says it can for the language (`voice.mode_on_device`, on). It speaks through the browser's speech synthesis, and only ever with a voice the browser marks as on the device (`localService`): a cloud voice is not used even when it is named in `voice.speak_voice`.
- **Keystone receives no audio and calls no model for voice mode.** There is no new route and no new stream event; the one thing the page asks the server is whether the chat is held, through the model route that was there (decision 1066). What was heard goes into the composer's box, and the composer's own send action sends it: a spoken message is an ordinary turn, so its model calls and tool calls are recorded as any other's (fixed rule 4).
- **Two seams for the next provider.** The machine (`web/app/src/voiceMode.ts`) is given a `Recognizer` and a `Speaker`. A transcriber and a voice on the owner's gateway would each be another thing of that shape, backed by two routes and two capabilities on the model seam. They are not built: the order is the browser now, the gateway when it serves a speech model, a paid service only if the owner asks.
- **Where the browser cannot.** No recognition (Firefox) or an address that is not secure: the button is dimmed and says why. No voice on the device: voice mode listens and sends, and the reply is shown and not spoken, with a sentence that says so.

## Why

- It can be built, proven and used today. The gateway path rests on a model nobody here can see, so building to it would be building to a guess.
- It is the local-first choice among what works today: the reply is always spoken on the device, and the listening is on the device where the browser can, with the rule for sensitive chats in decision 1066 covering where it cannot.
- It adds nothing to the server, so nothing about tenants, approvals, sensitive content or the record of calls is touched.

## What it costs

- In Chrome and Edge without the on-device recognizer, and in Safari, what the person says in a chat that is not held is heard by the browser maker's service, as with dictation. `voice.mode` off removes the button.
- The voice is the device's own, and differs from one device to the next.
- Interrupting by speaking depends on the browser listening while it speaks, which a phone's browser may not do (decision 1068).
- Nothing here was heard by a person: every sound is still to be tried with a microphone.
