# P10-12. Waiting, with words and songs

Status: ready
Lane: interface
Depends on: P4-03 (the chat screen), the turning mark in `web/app/src/Spinner.tsx`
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

To be filled in by the agent: branch `interface/p10-12-waiting-words-and-songs`, a short spec at `docs/plan/SPEC-waiting-words-and-songs.md`, decisions numbered from 0950, journal `docs/journal/2026-11-29-interface-014.md`, the part's doc in `docs/architecture/` (extend the chat screen's doc).
