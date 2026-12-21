# P10-02. Voice mode

Status: provisional
Lane: interface + models
Depends on: P10-01
Owner gate: The owner's choice of voice provider, if the agent's recommendation needs a paid service.
Built without the gate: Dictation, and voice mode on a local or browser provider.
Scope: Spoken conversation; the provider is chosen in this item, local first where possible.
Proof: A spoken turn round-trips; the provider choice has a decision record.

See `docs/plan/PLAN.md` for the design this item delivers, and `docs/plan/PARALLEL.md` for lanes and gates.

## Plan and result

### Plan (interface lane, December 20, 2026)

Branch `interface/p10-02-voice-mode`, cut from `main` at 87ed179, in the worktree `.claude/worktrees/interface-p10-02-voice-mode`. The owner asked for the item to be started. New code goes in new files; every existing line changed in a shared file is listed in the journal.

**The provider (decision 1065).** The browser, both ways, on the device first: the browser's speech recognition hears (the recognizer dictation already uses, asked to work on the device where the browser can), and the browser's speech synthesis speaks, with a voice on the device only. No key, no model, no audio to Keystone, no new route: a spoken message is an ordinary message. A speech model on the owner's own gateway, as a `speech` and a `transcription` capability on the model seam, is the next provider behind the same two seams (`Recognizer`, `Speaker`); it is written down and not built, because nothing here can tell whether the gateway serves one. A paid hosted voice is behind the owner's gate and is not built to.

**Fixed rule 3 (decision 1066).** In a chat held for sensitive content voice mode listens only when the browser recognizes on the device; otherwise it does not listen there and says why. A reply is always spoken by a voice on the device, in every chat, so its words never leave it.

1. **The machine, a new `web/app/src/voiceMode.ts`** with no imports, so Node runs it as it is. Phases `off`, `listening`, `replying`, `speaking`, `paused`. It is given a recognizer factory, a speaker, a clock, the settings, and three outward calls: write final words into the box, ask the composer to send, and say its view changed. Heard words go in the box; after a pause of `voice.mode_pause` the composer's own send sends them, as an ordinary turn. The reply's words are cut into sentences as they arrive, cleaned of markup, and spoken one after another. The main control interrupts a reply (the voice stops, the turn goes on) and pauses or resumes listening; speaking over a reply interrupts it too, with the reply's own echo told apart by its words (`voice.mode_interrupt`). While an approval card waits it does not listen and says the answer is on the card: it is given no way to answer one. Silence for `voice.mode_idle` pauses it. A browser that cannot speak while it listens is found out (the voice does not start within `voice.speech_start_wait`) and is spoken to without listening from then on.
2. **The screen, a new `web/app/src/VoiceControls.tsx` and `voice-mode.css`**: the session kept outside the composers, so it lives through the new chat's move to its own address; `useVoiceMode` joins the browser's recognizer and `speechSynthesis` to the machine and feeds it the chat's turn (`useLive`), its waiting cards (`useApprovals`) and whether it is held (the model route's answer); `VoiceButton` in the composer's row and `VoicePanel` over the box: a dot and what it is doing, the words still being heard, a round control of 56 px and a way out of 44 px. Offered on the new chat and in a chat. In `Composer.tsx`: the hook, the panel, the button in each row, and the phone's composer kept open while voice mode is on. A `voice` icon in `Icon.tsx`.
3. **Settings, added to `settings/voice.json`**: `voice.mode`, `voice.mode_pause`, `voice.mode_interrupt`, `voice.mode_idle`, `voice.mode_on_device`, `voice.speak_voice`, `voice.speak_rate`, `voice.speech_start_wait`. On as shipped.
4. **The proof**: `web/app/test/voiceMode.test.ts` with a fake recognizer, a fake speaker and a fake clock: a spoken turn round-trips (heard, shown, sent by the composer's send, the reply spoken as it arrives, listening again); interrupting by the control and by speaking; the echo is not an interruption; a waiting card stops listening and nothing answers it; a held chat listens only on the device; only a device's voice speaks; markup is not read aloud; each way it pauses and leaves. A standing check, `voicemode`, in a new `tools/verify/voicemode.go`: those tests when Node is present, and always the source (no send, no network call and no approval answer in the voice files, no import in the machine, one send path in the composer) and the settings.
5. **The write-up**: `docs/architecture/voice-mode.md` with its `componentDocs` line and overview row, decisions 1065 to 1068, `docs/journal/2026-12-20-interface-038.md`, the status.

Left for a person with a microphone: every real sound. Left for later: a speech model on the gateway; voice mode on a project's page; the same rule-3 guard for dictation.

### Result (December 20, 2026)

Built as planned: `docs/architecture/voice-mode.md`, decisions 1065 to 1068, journal `docs/journal/2026-12-20-interface-038.md`. A spoken turn round-trips in the tests and in a browser with stand-ins for the recognizer and the voice.

Two things differ from the plan. Whether a chat is held is asked of the server before a recognizer that is not the device's is opened, and again at each step of a reply, because the page's own copy is read only when a turn ends (decision 1066); the file that asks is `web/app/src/heldSpeech.ts`. And the same guard was put on dictation now, not left for later, since it uses the same recognizer in the same chats. The wait setting is `voice.mode_start_wait`.

Provisional until the owner has spoken to it: no real sound was used. No paid provider is wanted for it; his choice is needed only if he ever wants one.
