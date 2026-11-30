// While a reply has no words yet (P10-12): the settings, the season, the
// clock from time to line, word and note, going on from the kept line, the
// rotating words, when sound may play, and what reduced motion turns off.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import {
  audioSessionType,
  chosenSongs,
  effectsFor,
  frequencyOf,
  inSeason,
  voiceGain,
  lineMs,
  midiOf,
  momentAt,
  monthDay,
  nextPosition,
  readSong,
  readSongs,
  readWaitSettings,
  resumeFrom,
  savedAfter,
  soundMayPlay,
  styleNow,
  waitsAtFoot,
  wordAt,
  type SongData,
  type WaitSettings,
} from "../src/waiting.ts";
import { waitSongs } from "../src/waitSongs.ts";

// The settings as the route gives them with nothing changed: the defaults
// of the real settings/interface.json.
const file = JSON.parse(readFileSync(fileURLToPath(new URL("../../../settings/interface.json", import.meta.url)), "utf8")) as { settings: { key: string; default: string }[] };
const defaults = file.settings.map((s) => ({ key: s.key, value: s.default }));
const set = (over: Record<string, string>) => defaults.map((s) => (s.key in over ? { ...s, value: over[s.key] } : s));
const read = (over: Record<string, string> = {}) => readWaitSettings(set(over)) as WaitSettings;

// Two short invented songs, to test the clock with easy numbers: at 60 beats
// a minute and a tempo of 1, a beat is a second.
const tiny: SongData[] = [
  { id: "one", title: "One", year: 1800, bpm: 60, bells: false, lines: [{ words: "La la/la", notes: "C4 D4*.5 E4*.5" }, { words: "Lo", notes: "G4*2", rest: 1 }] },
  { id: "two", title: "Two", year: 1800, bpm: 120, bells: true, lines: [{ words: "Hey ho", notes: "A4 B4" }] },
];
const songs = readSongs(tiny);

test("the defaults: seasonal, November 25 to January 6, sound off and gentle, every song", () => {
  const s = read();
  assert.equal(s.style, "seasonal");
  assert.equal(s.seasonStart, "11-25");
  assert.equal(s.seasonEnd, "01-06");
  assert.equal(s.sound, false, "the tune starts off for everyone");
  // Half: heard on a phone's speaker, still gentle (decision 0955; it was 0.25, which a phone all but lost).
  assert.ok(s.volume > 0 && s.volume <= 0.5, "gentle by default");
  assert.equal(s.tempo, 1);
  assert.equal(s.songsAllowed, true);
  assert.equal(s.words[0], "Thinking");
  assert.ok(s.words.length >= 4);
  assert.deepEqual(chosenSongs(waitSongs, s.songs).map((x) => x.id), waitSongs.map((x) => x.id), "the default names every song");
});

test("settings that are missing give nothing, and numbers out of range are brought in", () => {
  assert.equal(readWaitSettings(defaults.filter((s) => s.key !== "interface.wait_sound")), undefined);
  assert.equal(readWaitSettings([]), undefined);
  const s = read({ "interface.wait_volume": "7", "interface.wait_tempo": "0.1", "interface.wait_words_seconds": "0", "interface.wait_words": " , ", "interface.wait_style": "nonsense" });
  assert.equal(s.volume, 1);
  assert.equal(s.tempo, 0.5);
  assert.equal(s.wordSeconds, 0.5);
  assert.deepEqual(s.words, ["Thinking"]);
  assert.equal(s.style, "seasonal");
  assert.equal(read({ "interface.wait_volume": "loud" }).volume, 0, "a volume that does not read is silent");
});

test("the season runs across New Year, both ends included", () => {
  const day = (y: number, m: number, d: number) => new Date(y, m - 1, d, 12);
  assert.equal(inSeason(day(2026, 11, 24), "11-25", "01-06"), false);
  assert.equal(inSeason(day(2026, 11, 25), "11-25", "01-06"), true);
  assert.equal(inSeason(day(2026, 12, 31), "11-25", "01-06"), true);
  assert.equal(inSeason(day(2027, 1, 1), "11-25", "01-06"), true);
  assert.equal(inSeason(day(2027, 1, 6), "11-25", "01-06"), true);
  assert.equal(inSeason(day(2027, 1, 7), "11-25", "01-06"), false);
  assert.equal(inSeason(day(2027, 7, 4), "11-25", "01-06"), false);
  // A season within one year.
  assert.equal(inSeason(day(2027, 7, 4), "07-01", "07-31"), true);
  assert.equal(inSeason(day(2027, 8, 1), "07-01", "07-31"), false);
  // A season that does not read is never in.
  assert.equal(inSeason(day(2026, 12, 25), "13-01", "01-06"), false);
  assert.equal(inSeason(day(2026, 12, 25), "christmas", "01-06"), false);
  assert.equal(monthDay("02-30"), undefined);
  assert.deepEqual(monthDay("2-29"), { month: 2, day: 29 });
});

test("the style: seasonal sings in the season, and the admin's switch means words for everyone", () => {
  const dec = new Date(2026, 11, 20, 12);
  const jul = new Date(2027, 6, 20, 12);
  assert.equal(styleNow(read(), dec), "songs");
  assert.equal(styleNow(read(), jul), "words");
  assert.equal(styleNow(read({ "interface.wait_style": "songs" }), jul), "songs");
  assert.equal(styleNow(read({ "interface.wait_style": "words" }), dec), "words");
  assert.equal(styleNow(read({ "interface.wait_style": "songs", "interface.wait_songs_allowed": "false" }), dec), "words");
});

test("the chosen songs keep the setting's order, ignore ids not known, and fall back to all", () => {
  assert.deepEqual(chosenSongs(songs, ["two", "one"]).map((s) => s.id), ["two", "one"]);
  assert.deepEqual(chosenSongs(songs, ["two", "rudolph", "two"]).map((s) => s.id), ["two"]);
  assert.deepEqual(chosenSongs(songs, ["rudolph"]).map((s) => s.id), ["one", "two"]);
  assert.deepEqual(chosenSongs(songs, []).map((s) => s.id), ["one", "two"]);
});

test("the rotating words: the first, then the next every few seconds, round again", () => {
  assert.equal(wordAt(4, 2.5, 0), 0);
  assert.equal(wordAt(4, 2.5, 2499), 0);
  assert.equal(wordAt(4, 2.5, 2500), 1);
  assert.equal(wordAt(4, 2.5, 10000), 0);
  assert.equal(wordAt(1, 2.5, 99999), 0);
  assert.equal(wordAt(3, 0, 600), 1, "half a second is the least");
});

test("pitches and their frequencies", () => {
  assert.equal(midiOf("C4"), 60);
  assert.equal(midiOf("A4"), 69);
  assert.equal(midiOf("F#4"), 66);
  assert.equal(midiOf("Bb3"), 58);
  assert.equal(midiOf("H4"), undefined);
  assert.equal(midiOf("C"), undefined);
  assert.equal(frequencyOf(69), 440);
  assert.ok(Math.abs(frequencyOf(60) - 261.63) < 0.01);
});

test("a song's lines are read into words with their notes and beats", () => {
  const line = songs[0].lines[0];
  assert.equal(line.text, "La lala");
  assert.deepEqual(
    line.words.map((w) => [w.text, w.start, w.end]),
    [
      ["La", 0, 1],
      ["lala", 1, 2],
    ],
  );
  assert.equal(line.beats, 2);
  assert.equal(songs[0].lines[1].beats, 3, "a rest is part of its line");
  assert.equal(lineMs(line, 60, 1), 2000);
  assert.equal(lineMs(line, 60, 2), 1000, "the tempo setting multiplies the song's own");
  // Several notes on one syllable.
  const slurred = readSong({ id: "s", title: "S", year: 1800, bpm: 60, bells: false, lines: [{ words: "Si/lent night", notes: "A4*.75+B4*.25 A4 F#4" }] }).song!;
  assert.equal(slurred.lines[0].words[0].text, "Silent");
  assert.equal(slurred.lines[0].words[0].notes.length, 3, "two notes on Si, one on lent");
  assert.equal(slurred.lines[0].words[1].start, 2);
});

test("a song with a syllable and no note, a pitch that is not one, or no lines is refused", () => {
  const bad = (lines: SongData["lines"]) => readSong({ id: "bad", title: "Bad", year: 1800, bpm: 60, bells: false, lines }).problems;
  assert.match(bad([{ words: "La la la", notes: "C4 D4" }]).join(), /3 syllables and 2 notes/);
  assert.match(bad([{ words: "La", notes: "X9" }]).join(), /not a pitch/);
  assert.match(bad([{ words: "La", notes: "C4*0" }]).join(), /length/);
  assert.match(bad([{ words: "La//la", notes: "C4 D4 E4" }]).join(), /empty syllable/);
  assert.match(bad([]).join(), /no lines/);
  assert.equal(readSongs([...tiny, { ...tiny[0], id: "broken", lines: [{ words: "La", notes: "" }] }]).length, 2, "a song that does not read is left out");
});

test("the clock maps the time waited to the line, the word and the note", () => {
  const at = (ms: number, tempo = 1) => momentAt(songs, { song: 0, line: 0 }, ms, tempo);
  assert.deepEqual([at(0).pos, at(0).word, at(0).note], [{ song: 0, line: 0 }, 0, 0]);
  assert.deepEqual([at(999).word, at(999).note], [0, 0]);
  assert.deepEqual([at(1000).word, at(1000).note], [1, 1]);
  assert.deepEqual([at(1500).word, at(1500).note], [1, 2], "the second syllable of a word is a note of the same word");
  // The next line, its rest, and the next song at the first song's end.
  assert.deepEqual([at(2000).pos, at(2000).word], [{ song: 0, line: 1 }, 0]);
  assert.deepEqual([at(4500).pos, at(4500).word], [{ song: 0, line: 1 }, 1], "in the rest every word is sung");
  assert.deepEqual(at(5000).pos, { song: 1, line: 0 });
  // The second song is twice as fast: a beat is half a second.
  assert.deepEqual([at(5500).word, at(5999).word], [1, 1]);
  assert.deepEqual(at(6000).pos, { song: 0, line: 0 }, "after the last song, the first again");
  // A tempo of 2 halves every length.
  assert.deepEqual(at(1000, 2).pos, { song: 0, line: 1 });
  // The beat inside a line, which the tune is started from.
  assert.equal(at(2500).beat, 0.5);
});

test("going on from the kept line: the next wait starts from the line after the last one shown", () => {
  assert.deepEqual(resumeFrom(undefined, songs), { song: 0, line: 0 });
  assert.deepEqual(resumeFrom("junk", songs), { song: 0, line: 0 });
  assert.deepEqual(resumeFrom({ song: "one", line: 1 }, songs), { song: 0, line: 1 });
  assert.deepEqual(resumeFrom({ song: "two", line: 0 }, songs), { song: 1, line: 0 });
  assert.deepEqual(resumeFrom({ song: "one", line: 9 }, songs), { song: 0, line: 0 }, "a line the song no longer has starts it over");
  assert.deepEqual(resumeFrom({ song: "gone", line: 1 }, songs), { song: 0, line: 0 });
  // A wait of a moment showed one line; the next goes on from the next one.
  assert.deepEqual(savedAfter(songs, { song: 0, line: 0 }), { song: "one", line: 1 });
  // At a song's end the song may change.
  assert.deepEqual(savedAfter(songs, { song: 0, line: 1 }), { song: "two", line: 0 });
  assert.deepEqual(savedAfter(songs, { song: 1, line: 0 }), { song: "one", line: 0 });
  assert.deepEqual(nextPosition(songs, { song: 1, line: 0 }), { song: 0, line: 0 });
  // Kept, then read back: a round trip through the browser's storage.
  const kept = JSON.parse(JSON.stringify(savedAfter(songs, { song: 0, line: 0 })));
  const from = resumeFrom(kept, songs);
  assert.deepEqual(momentAt(songs, from, 0, 1).pos, { song: 0, line: 1 });
  // The kept song is found by id, so a list in another order still goes on from it.
  const turned = [songs[1], songs[0]];
  assert.deepEqual(resumeFrom(kept, turned), { song: 1, line: 1 });
});

test("sound never plays without the setting on and a gesture, nor in a hidden page or after the wait", () => {
  const on = { setting: true, singing: true, gestured: true, hidden: false, waiting: true };
  assert.equal(soundMayPlay(on), true);
  assert.equal(soundMayPlay({ ...on, setting: false }), false, "the person's setting is off");
  assert.equal(soundMayPlay({ ...on, gestured: false }), false, "no gesture yet, as on a page just loaded");
  assert.equal(soundMayPlay({ ...on, hidden: true }), false, "the page was hidden");
  assert.equal(soundMayPlay({ ...on, waiting: false }), false, "the first words came or the turn ended");
  assert.equal(soundMayPlay({ ...on, singing: false }), false, "words, not a song");
  // Every combination without both the setting and a gesture is silent.
  for (const setting of [false, true])
    for (const gestured of [false, true])
      for (const hidden of [false, true]) if (!(setting && gestured)) assert.equal(soundMayPlay({ setting, singing: true, gestured, hidden, waiting: true }), false);
  // And the default setting is off.
  assert.equal(soundMayPlay({ ...on, setting: read().sound }), false);
});

test("reduced motion turns off the rising notes and the fades", () => {
  assert.deepEqual(effectsFor(true), { risingNotes: false, fades: false });
  assert.deepEqual(effectsFor(false), { risingNotes: true, fades: true });
});

test("the foot waits while nothing is written and the model is at most thinking", () => {
  const thinking = (running: boolean) => ({ kind: "steps", steps: [{ kind: "thinking", running }] });
  assert.equal(waitsAtFoot([]), true);
  assert.equal(waitsAtFoot([thinking(true)]), true);
  assert.equal(waitsAtFoot([thinking(false)]), false, "thinking done: the words are coming");
  assert.equal(waitsAtFoot([{ kind: "steps", steps: [{ kind: "thinking", running: false }, { kind: "tool", running: true }] }]), false, "a tool says what it is doing");
  assert.equal(waitsAtFoot([thinking(true), { kind: "text" }]), false, "the first words stop it");
  assert.equal(waitsAtFoot([{ kind: "note" }]), false);
  assert.equal(waitsAtFoot([{ kind: "error" }]), false);
});

test("a real thinking model's shapes wait at the foot: thinking that closes and opens again, and an empty one", () => {
  const steps = (...running: boolean[]) => ({ kind: "steps", steps: running.map((r) => ({ kind: "thinking", running: r })) });
  // A model that thinks in two stretches, the first stored or closed.
  assert.equal(waitsAtFoot([steps(false, true)]), true);
  // A thinking block that has opened and holds no text yet.
  assert.equal(waitsAtFoot([steps(true)]), true);
  // Words and then more thinking: the words are on the screen, so no song.
  assert.equal(waitsAtFoot([steps(false), { kind: "text" }, steps(true)]), false);
  // A note last (waiting behind another turn, or connecting again) has the mark on its own line.
  assert.equal(waitsAtFoot([steps(true), { kind: "note" }]), false);
});

test("the tune is clearly heard at the default volume and never past full scale", () => {
  const volume = read().volume;
  assert.equal(volume, 0.5, "the default in settings/interface.json");
  // A bell voice is a triangle and a sine a quarter as loud, about 1.25 at a note's top.
  const peak = (v: number) => voiceGain(v) * 0.9 * 1.25;
  assert.ok(peak(volume) >= 0.3, `the default's peak, ${peak(volume).toFixed(2)}, is loud enough for a phone's speaker`);
  assert.ok(peak(1) <= 1, "the loudest note stays under full scale");
  assert.equal(voiceGain(0), 0);
  assert.equal(voiceGain(7), voiceGain(1), "a volume past 1 is 1");
  assert.equal(voiceGain(-1), 0);
  assert.equal(voiceGain(Number.NaN), 0);
});

test("the silent switch is played through only for someone with the tune on", () => {
  assert.equal(audioSessionType(true), "playback");
  assert.equal(audioSessionType(false), "auto");
  assert.equal(audioSessionType(read().sound), "auto", "the default setting leaves the switch alone");
});

test("a new word or line never fades in from nothing", () => {
  const css = readFileSync(fileURLToPath(new URL("../src/wait.css", import.meta.url)), "utf8");
  const frames = /@keyframes\s+wait-in\s*\{\s*from\s*\{([^}]*)\}/.exec(css);
  assert.ok(frames, "wait.css has the wait-in fade");
  const opacity = /opacity:\s*([\d.]+)/.exec(frames[1]);
  assert.ok(opacity && Number(opacity[1]) >= 0.3, "the fade starts from a visible line, so one the browser does not advance is still read");
});