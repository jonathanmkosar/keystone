# P10-12. Waiting, with words and songs

Status: provisional: waits on the owner's look and listen
Lane: interface
Depends on: P4-03
Owner gate: None. The owner's live look and listen is the check (November 29, 2026: "make the waiting text rotate... graphics where text make seem like it singing a song... Jingle Bells... highlight as you go over and sing... music too. Gimmicky but fun").
Built without the gate: Everything.
Scope: While a reply has no words yet, the line beside the turning mark stops always saying "Thinking". Either it rotates through short waiting words, or Keystone sings: the lyrics of a public-domain song appear a line at a time, each word lit as it is sung, small notes rise from the mark, and, only if the person turns sound on, the browser plays the tune. Settings for all of it. No server change beyond the settings registry.

## What the owner asked for, in his words turned into rules

- **Rotating words.** A list of waiting words (Thinking, Pondering, Working it out, Looking into it, and so on), one every few seconds, fading between them. The list and the pace are settings.
- **Sing-along.** A song shown karaoke-style: the current line under the mark, the word being sung lit in copper, the sung words full colour, the rest muted. The mark looks like it is singing: small notes (♪ ♫) drift up and fade, in step with the beat. It is fine to be playful; it must still look like Keystone (tokens from `design/README.md`, no new colours).
- **Music.** The melody played with the Web Audio API, a soft bell-like voice (sine or triangle with a short envelope; a light sleigh-bell tick on the beat for Jingle Bells is welcome). No audio files, nothing fetched. Word highlighting and notes follow the same clock as the tune, so they stay in step whether sound is on or off.

## Rules that cannot bend

- **Public-domain songs only**, lyrics and melodies both, each written down by the agent with its year and why it is public domain in the spec. Jingle Bells (1857), Deck the Halls, We Wish You a Merry Christmas, O Christmas Tree, Jolly Old Saint Nicholas, Up on the Housetop, Joy to the World and Silent Night are fine. Nothing still under copyright (no Rudolph, Frosty, Let It Snow, All I Want for Christmas, Jingle Bell Rock, and so on), and no lyrics taken from a modern arrangement. The songs live as data (a TypeScript or JSON file of lines, words, note pitches and lengths), not as code.
- **Sound starts off** for everyone, a person setting. Turning it on is a small speaker button beside the singing line, which also mutes it; the choice is remembered. Audio only starts from a gesture (the send itself counts; the AudioContext is resumed then), never by surprise on page load, never in a background tab (stop when the page is hidden), and it stops the moment the reply's first words arrive or the turn ends. Volume is a setting and quiet by default.
- **Accessibility.** Screen readers still hear only "Keystone is working" (the lyrics are `aria-hidden`; no live region announces each word). With reduced motion: no rising notes and no fading; the line still changes, and sound still follows the person's choice.
- **Short waits.** A wait of a second shows one line, which is fine. Where the song was left is remembered in the browser, so the next wait goes on from the next line rather than always starting with "Dashing through the snow". The song may change at the end of a song.
- Nothing about the wait goes to the server or the audit log; it is all in the browser.

## Settings (`settings/interface.json`, person scope unless said)

- `interface.wait_style`: `words`, `songs` or `seasonal` (songs from `interface.wait_season_start` to `interface.wait_season_end`, words otherwise). Default `seasonal`, season November 25 to January 6, so the owner sees it now.
- `interface.wait_words` and `interface.wait_words_seconds`.
- `interface.wait_songs`: which songs, by id; default all of them.
- `interface.wait_sound` (off) and `interface.wait_volume`.
- `interface.wait_tempo` (a multiplier on each song's own tempo).
- The admin can turn the songs off for everyone (install scope), as with other person settings.
- Shown in Settings → General under a "While Keystone works" group.

## Proof

- Unit tests (`web/app/test/*.ts`): the clock that maps time to line and word; the season check across New Year; resuming from the remembered line; the song data is well formed (every word has a note, every line ends); reduced motion turns off the rising notes; sound never starts without the setting on and a gesture.
- A song test that every song file names its source year and that the list holds only the allowed public-domain songs.
- `npm run build` and `npm test` in `web/app`, `web/dist` rebuilt and committed, and `go run ./tools/verify` green.
- A look in a real browser on a stand-in Keystone (not 9080): screenshots of words mode and songs mode in light and dark, at desktop and phone widths.

## Plan

Branch `interface/p10-12-waiting-words-and-songs`, cut from `reboot` at d4fc321. Spec `docs/plan/SPEC-waiting-words-and-songs.md`, decisions from 0950, journal `docs/journal/2026-11-29-interface-014.md`, the chat screen's doc `docs/architecture/web.md` extended.

1. **Settings** in `settings/interface.json`, every one under `interface.wait_`, so the General screen puts them under one heading, "While Keystone works" (one line in `settingsView.ts`'s list of headings). Person scope, and one install switch for the songs.
2. **The songs as data**, `web/app/src/waitSongs.ts`: for each song its id, title, year, source and why it is public domain, its tempo, and its lines as words split into syllables with one note token (pitch and length) for each syllable. It imports nothing.
3. **The logic**, `web/app/src/waiting.ts`, plain functions with no imports, so Node's test runner runs them as they are: reading the settings, the season check, the clock from time to line, word and note, where to go on from, the rotating words, whether sound may play, and what reduced motion turns off.
4. **The sound**, `web/app/src/waitSound.ts`: one AudioContext made or resumed only in a gesture (the send, or the speaker button), a soft bell voice and a sleigh-bell tick made in code. Nothing fetched.
5. **The line**, `web/app/src/WaitLine.tsx` and `wait.css`, drawn by `ReplySpinner` in place of "Thinking": rotating words, or the song a line at a time with the sung word in copper and notes rising from the mark, and the speaker button. Shared edits kept to a few lines in `Spinner.tsx`, `Conversation.tsx`, `Composer.tsx` (the send wakes the sound), `Icon.tsx` (two icons) and `settingsView.ts` (the heading).
6. **Proof**: `web/app/test/waiting.test.ts` and `waitSongs.test.ts`; `npm run build`, `npm test`, `web/dist` rebuilt; `go run ./tools/verify`; a look on a stand-in Keystone in light and dark, desktop and phone.

Left for later, if the owner wants them: songs whose melody could not be checked against a public-domain score while this was built.

## Result

Built, November 29, 2026, on `interface/p10-12-waiting-words-and-songs`. Journal `docs/journal/2026-11-29-interface-014.md`, spec `docs/plan/SPEC-waiting-words-and-songs.md`, decisions 0950 to 0953, the chat screen's part in `docs/architecture/web.md`.

- While a reply has no words yet and the model is at most thinking, the mark at the reply's foot rotates the waiting words or sings a song: one line at a time, the sung word in copper, notes rising from the mark on the beat. The first words, a tool call or the end of the turn end it (decision 0950).
- Three public-domain songs as data: Jingle Bells (1857), Joy to the World (1719, tune 1839), Silent Night (1818, English 1859). We Wish You a Merry Christmas, O Christmas Tree, Deck the Halls, Jolly Old Saint Nicholas and Up on the Housetop are left out for the reasons in the spec (decision 0951); the last three were added in the follow-up below.
- The tune: Web Audio only, off by default, the speaker button beside the line (it is the person's `interface.wait_sound`), woken only by the send or the speaker, silent once the page is hidden, quiet by default (decisions 0952, 0953).
- Ten settings in `settings/interface.json` under "While Keystone works"; `interface.wait_style` defaults to `seasonal`, November 25 to January 6.
- Proof: `test/waiting.test.ts` and `test/waitSongs.test.ts`; `npm run build` and `npm test`; `go run ./tools/verify`; a look on a stand-in Keystone in light and dark at 1280 and 390 pixels, with the AudioContext checked to be made only on the send and to schedule nothing once hidden.
- Provisional: the owner's look and listen. The tune was not heard by anyone while it was built.

**Follow-up, November 29, 2026**, on `interface/p10-12-more-carols-b`, journal `docs/journal/2026-11-29-interface-015.md`, decision 0954. The owner said yes to the three songs left out.

- Added, each checked note by note against a public-domain score named in its new `checked` field: Deck the Halls (Oliphant's words and Thomas's setting of Nos Galan, Welsh Melodies, 1862), Up on the Housetop (Hanby's words and tune, The Forest Choir, 1867) and Jolly Old Saint Nicholas (Miller's words of 1865 and Murray's tune, School Chimes, 1874, and Franklin Square Song Collection, 1881). Each is sung as that score prints it, which for the first two is a little different from today's versions (decision 0954).
- Jingle Bells checked against Sawyer's 1911 arrangement and a public-domain engraving of the refrain: every pitch matched, and nothing was changed.
- `interface.wait_songs` defaults to all six, in the order Jingle Bells, Deck the Halls, Up on the Housetop, Joy to the World, Jolly Old Saint Nicholas, Silent Night. `test/waitSongs.test.ts` now also requires every song to name the score its tune was checked against.
- Still left out: We Wish You a Merry Christmas and O Christmas Tree, for the reasons in the spec.

**Follow-up, November 29, 2026: the wait on the owner's iPhone**, on `interface/p10-12-wait-on-phone`, journal `docs/journal/2026-11-29-interface-019.md`, decisions 0955 and 0956. On his iPhone in Safari, with Qwen 3.8 27B thinking behind the local gateway and the tune on, the thinking box said "Thinking" with its caret, and the mark at the reply's foot stood alone: no line, no speaker, no sound. That arrangement is drawn only when the foot waits, so the waiting line was drawn. A stand-in gateway streaming reasoning as a thinking model does, through the real Chat Completions adapter, drew the same arrangement in the browser pane at 390 pixels, with the lyric and speaker beside the mark; the cause on the phone is not proven (no WebKit here). What the stand-in did show, and what was changed: a new word or line faded in from opacity 0, so a fade the browser did not advance left the line unseen; it now starts at 0.4 (decision 0956). The reply is also drawn again about 30 milliseconds after the send (its key goes from `rsaid` to the message's id), so the first line starts twice; that was left alone. For the sound (decision 0955): a silent sample started inside the gesture to unlock iOS, `navigator.audioSession.type = "playback"` for someone with the tune on so it plays through the silent switch, a held-back context asked again, and the default louder (`interface.wait_volume` 0.5, gain 0.8 of it, where it was 0.25 and 0.35). The speaker's icon is 20 pixels in its 44-pixel button. Still provisional: the owner's look and listen on the iPhone.
