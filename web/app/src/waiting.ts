// While a reply has no words yet (P10-12): what the line beside the turning
// mark shows, worked out here as plain functions. The waiting words rotate,
// or a public-domain song (waitSongs.ts) is sung a line at a time, the word
// being sung lit, on one clock that the tune, the lit word and the rising
// notes all follow. WaitLine.tsx draws it and waitSound.ts plays it.
// docs/plan/SPEC-waiting-words-and-songs.md is the spec, and the chat
// screen's part of docs/architecture/web.md describes it.
//
// Nothing here is sent anywhere: the wait lives in the browser. This file
// imports nothing, so Node's own test runner runs it as it is (decision
// 0501): web/app/test/waiting.test.ts.

// ---------------------------------------------------------------------------
// The settings, from settings/interface.json, read from the settings route.
// ---------------------------------------------------------------------------

export type WaitStyle = "words" | "songs" | "seasonal";

export type WaitSettings = {
  /** interface.wait_style */
  style: WaitStyle;
  /** interface.wait_season_start and interface.wait_season_end, as month and day such as 11-25. */
  seasonStart: string;
  seasonEnd: string;
  /** interface.wait_words, split at its commas. Never empty. */
  words: string[];
  /** interface.wait_words_seconds, half a second at least. */
  wordSeconds: number;
  /** interface.wait_songs, the ids in their order. */
  songs: string[];
  /** interface.wait_sound */
  sound: boolean;
  /** interface.wait_volume, from 0 to 1. */
  volume: number;
  /** interface.wait_tempo, from 0.5 to 2. */
  tempo: number;
  /** interface.wait_songs_allowed: the admin's switch for the whole install. */
  songsAllowed: boolean;
};

/** What a person's waiting shows while the settings have not been read: the old word, alone. */
export const fallbackWord = "Thinking";

const clamp = (n: number, least: number, most: number) => Math.min(most, Math.max(least, n));

/** A list setting's items: split at commas, trimmed, the empty ones left out. */
export function listOf(text: string): string[] {
  return text
    .split(",")
    .map((s) => s.trim())
    .filter((s) => s !== "");
}

/**
 * The settings, read from the settings route's list. Undefined when one is
 * missing: the line then says "Thinking", as it did before, since the values
 * live in the registry and never here. A number that does not read, or is
 * out of range, is brought to the nearest value that does.
 */
export function readWaitSettings(list: readonly { key: string; value: string }[]): WaitSettings | undefined {
  const value = (key: string) => list.find((s) => s.key === "interface." + key)?.value;
  const keys = ["wait_style", "wait_season_start", "wait_season_end", "wait_words", "wait_words_seconds", "wait_songs", "wait_sound", "wait_volume", "wait_tempo", "wait_songs_allowed"];
  if (keys.some((k) => value(k) === undefined)) return undefined;
  const number = (key: string, least: number, most: number, otherwise: number) => {
    const n = Number(value(key));
    return Number.isFinite(n) && value(key)!.trim() !== "" ? clamp(n, least, most) : otherwise;
  };
  const style = value("wait_style");
  const words = listOf(value("wait_words")!);
  return {
    style: style === "words" || style === "songs" ? style : "seasonal",
    seasonStart: value("wait_season_start")!.trim(),
    seasonEnd: value("wait_season_end")!.trim(),
    words: words.length > 0 ? words : [fallbackWord],
    wordSeconds: number("wait_words_seconds", 0.5, 600, 2.5),
    songs: listOf(value("wait_songs")!),
    sound: value("wait_sound") === "true",
    volume: number("wait_volume", 0, 1, 0),
    tempo: number("wait_tempo", 0.5, 2, 1),
    songsAllowed: value("wait_songs_allowed") === "true",
  };
}

// ---------------------------------------------------------------------------
// Words or songs: the style, and the season.
// ---------------------------------------------------------------------------

/** "11-25" as month and day. Undefined when it is not a real day of the year. */
export function monthDay(text: string): { month: number; day: number } | undefined {
  const m = /^(\d{1,2})-(\d{1,2})$/.exec(text.trim());
  if (!m) return undefined;
  const month = Number(m[1]);
  const day = Number(m[2]);
  const days = [31, 29, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
  if (month < 1 || month > 12 || day < 1 || day > days[month - 1]) return undefined;
  return { month, day };
}

/**
 * Whether a day is in the season, both ends included, in the browser's own
 * time. A season whose end comes before its start runs across New Year, as
 * November 25 to January 6 does. A season that does not read is never in.
 */
export function inSeason(now: Date, start: string, end: string): boolean {
  const a = monthDay(start);
  const b = monthDay(end);
  if (!a || !b) return false;
  const x = (now.getMonth() + 1) * 100 + now.getDate();
  const from = a.month * 100 + a.day;
  const to = b.month * 100 + b.day;
  return from <= to ? x >= from && x <= to : x >= from || x <= to;
}

/** What this wait shows. The admin's switch off means words for everyone. */
export function styleNow(s: WaitSettings, now: Date): "words" | "songs" {
  if (!s.songsAllowed) return "words";
  if (s.style === "seasonal") return inSeason(now, s.seasonStart, s.seasonEnd) ? "songs" : "words";
  return s.style;
}

/** The songs a person chose, in the order the setting names them. None known: all of them. */
export function chosenSongs<T extends { id: string }>(all: readonly T[], ids: readonly string[]): T[] {
  const picked = ids.map((id) => all.find((s) => s.id === id)).filter((s): s is T => s !== undefined);
  const once = picked.filter((s, i) => picked.indexOf(s) === i);
  return once.length > 0 ? once : [...all];
}

// ---------------------------------------------------------------------------
// The rotating words.
// ---------------------------------------------------------------------------

/** Which word shows after ms milliseconds of waiting: the first, then the next every wordSeconds. */
export function wordAt(count: number, wordSeconds: number, ms: number): number {
  if (count <= 0) return 0;
  return Math.floor(Math.max(0, ms) / (Math.max(0.5, wordSeconds) * 1000)) % count;
}

// ---------------------------------------------------------------------------
// The songs, read from their data.
// ---------------------------------------------------------------------------

/** One note: a MIDI pitch, when it starts within its line and how long it lasts, both in beats. */
export type Note = { midi: number; start: number; beats: number };

/** A word of a line, with when it starts and ends, in beats, and its notes. */
export type Word = { text: string; start: number; end: number; notes: Note[] };

export type Line = { words: Word[]; notes: Note[]; text: string; beats: number };

export type Song = { id: string; title: string; bpm: number; bells: boolean; lines: Line[] };

/** A song as waitSongs.ts holds it. The same shape as SongSource there, which this file does not import. */
export type SongData = {
  id: string;
  title: string;
  year: number;
  bpm: number;
  bells: boolean;
  lines: readonly { words: string; notes: string; rest?: number }[];
};

const semitones: Record<string, number> = { C: 0, D: 2, E: 4, F: 5, G: 7, A: 9, B: 11 };

/** "F#4" as a MIDI number, where middle C, C4, is 60. Undefined when it is not a pitch. */
export function midiOf(name: string): number | undefined {
  const m = /^([A-G])(#|b)?([0-8])$/.exec(name);
  if (!m) return undefined;
  return 12 * (Number(m[3]) + 1) + semitones[m[1]] + (m[2] === "#" ? 1 : m[2] === "b" ? -1 : 0);
}

/** A MIDI pitch's frequency in hertz, A4 being 440. */
export function frequencyOf(midi: number): number {
  return 440 * Math.pow(2, (midi - 69) / 12);
}

/**
 * A song read from its data, or what is wrong with it. Each line's words
 * are split into syllables at spaces and at "/"; it must have exactly one
 * note token for each syllable, and every pitch and length must read.
 */
export function readSong(data: SongData): { song?: Song; problems: string[] } {
  const problems: string[] = [];
  const where = (i: number) => `${data.id} line ${i + 1}`;
  if (!/^[a-z][a-z0-9_]*$/.test(data.id)) problems.push(`the song id "${data.id}" is not lower-case words joined by underscores`);
  if (!(data.bpm > 0)) problems.push(`${data.id} has no tempo`);
  if (data.lines.length === 0) problems.push(`${data.id} has no lines`);
  const lines: Line[] = data.lines.map((l, i) => {
    const syllables = l.words.trim().split(/\s+/).map((w) => w.split("/"));
    const tokens = l.notes.trim().split(/\s+/).filter(Boolean);
    const count = syllables.reduce((n, w) => n + w.length, 0);
    if (l.words.trim() === "") problems.push(`${where(i)} has no words`);
    if (syllables.some((w) => w.some((s) => s === ""))) problems.push(`${where(i)} has an empty syllable`);
    if (tokens.length !== count) problems.push(`${where(i)} has ${count} syllables and ${tokens.length} notes`);
    if (l.rest !== undefined && !(l.rest >= 0)) problems.push(`${where(i)} has a rest that is not a length`);
    let beat = 0;
    let t = 0;
    const words: Word[] = syllables.map((w) => {
      const start = beat;
      const notes: Note[] = [];
      for (let s = 0; s < w.length; s++) {
        for (const part of (tokens[t] ?? "").split("+")) {
          const [pitch, length] = part.split("*");
          const midi = midiOf(pitch);
          const beats = length === undefined ? 1 : Number(length);
          if (midi === undefined) problems.push(`${where(i)} has "${part}", which is not a pitch such as D4 or F#4`);
          if (!(beats > 0) || !Number.isFinite(beats)) problems.push(`${where(i)} has "${part}", whose length is not a number of beats`);
          notes.push({ midi: midi ?? 60, start: beat, beats: beats > 0 ? beats : 1 });
          beat += beats > 0 ? beats : 1;
        }
        t++;
      }
      return { text: w.join(""), start, end: beat, notes };
    });
    return { words, notes: words.flatMap((w) => w.notes), text: words.map((w) => w.text).join(" "), beats: beat + (l.rest ?? 0) };
  });
  if (problems.length > 0) return { problems };
  return { song: { id: data.id, title: data.title, bpm: data.bpm, bells: data.bells, lines }, problems };
}

/** The songs that read, each once, in their order; the rest are left out, as waitSongs.test.ts would have said. */
export function readSongs(all: readonly SongData[]): Song[] {
  const songs: Song[] = [];
  for (const d of all) {
    const { song } = readSong(d);
    if (song && !songs.some((s) => s.id === song.id)) songs.push(song);
  }
  return songs;
}

// ---------------------------------------------------------------------------
// The clock: from the time waited to the line, the word and the note.
// ---------------------------------------------------------------------------

/** A line of a song in a list of songs. */
export type Position = { song: number; line: number };

/** How long a line lasts, rest included, in milliseconds. */
export function lineMs(line: Line, bpm: number, tempo: number): number {
  return (line.beats * 60000) / (bpm * tempo);
}

/** The line after this one: the next line, or at a song's end the first line of the next song. */
export function nextPosition(songs: readonly Song[], p: Position): Position {
  if (songs.length === 0) return { song: 0, line: 0 };
  const song = songs[p.song % songs.length];
  if (p.line + 1 < song.lines.length) return { song: p.song % songs.length, line: p.line + 1 };
  return { song: (p.song + 1) % songs.length, line: 0 };
}

/** Where a wait is, ms milliseconds after it started. */
export type Moment = {
  pos: Position;
  /** Beats into the line. */
  beat: number;
  /** Milliseconds into the line. */
  intoLine: number;
  /** The word being sung: -1 before the first, the number of words once the last has ended. */
  word: number;
  /** The last note that has started, counted from the line's first: -1 before it. */
  note: number;
};

/**
 * Where a wait that started at a line is after ms milliseconds, at the
 * person's tempo. The words, the notes and the tune all read this one clock,
 * so they stay in step whether the sound is on or off.
 */
export function momentAt(songs: readonly Song[], start: Position, ms: number, tempo: number): Moment {
  let pos = start;
  let left = Math.max(0, ms);
  // A wait is never longer than a few minutes; the bound only keeps a
  // broken clock from looping.
  for (let i = 0; i < 10000 && songs.length > 0; i++) {
    const song = songs[pos.song];
    const len = lineMs(song.lines[pos.line], song.bpm, tempo);
    if (left < len) break;
    left -= len;
    pos = nextPosition(songs, pos);
  }
  if (songs.length === 0) return { pos, beat: 0, intoLine: 0, word: -1, note: -1 };
  const song = songs[pos.song];
  const line = song.lines[pos.line];
  const beat = (left * song.bpm * tempo) / 60000;
  return { pos, beat, intoLine: left, word: wordIndexAt(line, beat), note: noteIndexAt(line, beat) };
}

/** The word being sung at a beat of its line: -1 before the first word, the number of words after the last. */
export function wordIndexAt(line: Line, beat: number): number {
  for (let i = 0; i < line.words.length; i++) {
    const w = line.words[i];
    if (beat < w.start) return i - 1;
    if (beat < w.end) return i;
  }
  return line.words.length;
}

/** The last note of a line that has started at a beat: -1 before the first. */
export function noteIndexAt(line: Line, beat: number): number {
  let n = -1;
  for (let i = 0; i < line.notes.length && line.notes[i].start <= beat; i++) n = i;
  return n;
}

// ---------------------------------------------------------------------------
// Going on from where the last wait stopped, kept in the browser.
// ---------------------------------------------------------------------------

/** What is kept in the browser between waits: the song by id, so a change to the list keeps it right. */
export type Saved = { song: string; line: number };

/** Where a wait starts: the line kept from the last one, or the first line of the first song. */
export function resumeFrom(saved: unknown, songs: readonly Song[]): Position {
  if (typeof saved !== "object" || saved === null) return { song: 0, line: 0 };
  const s = saved as Partial<Saved>;
  const song = songs.findIndex((x) => x.id === s.song);
  if (song < 0) return { song: 0, line: 0 };
  const line = typeof s.line === "number" && Number.isInteger(s.line) && s.line >= 0 && s.line < songs[song].lines.length ? s.line : 0;
  return { song, line };
}

/**
 * What to keep when a wait ends: the line after the one that was showing,
 * so the next wait goes on from there even when this one showed one line.
 */
export function savedAfter(songs: readonly Song[], shown: Position): Saved | undefined {
  if (songs.length === 0) return undefined;
  const next = nextPosition(songs, shown);
  return { song: songs[next.song].id, line: next.line };
}

// ---------------------------------------------------------------------------
// Sound, motion, and when the line is shown at all.
// ---------------------------------------------------------------------------

/**
 * Whether the tune may play now. Only when the person turned it on, a song
 * is being sung, the browser has had a gesture to start the sound with (the
 * send, or the speaker button), the page has not been hidden during this
 * wait, and the reply is still waiting for its first words.
 */
export function soundMayPlay(s: { setting: boolean; singing: boolean; gestured: boolean; hidden: boolean; waiting: boolean }): boolean {
  return s.setting && s.singing && s.gestured && !s.hidden && s.waiting;
}

/**
 * The gain of the tune's master, for a volume from 0 to 1. A bell voice is
 * two oscillators, which add up to about 1.25 at the top of a note, so 0.8
 * keeps the loudest note under full scale. The old factor, 0.35, with the
 * old default of 0.25, gave a master gain near 0.09, a note's top near
 * 0.1, which a phone's speaker all but loses
 * (the owner, November 29, 2026, decision 0955).
 */
export function voiceGain(volume: number): number {
  return Number.isFinite(volume) ? clamp(volume, 0, 1) * 0.8 : 0;
}

/**
 * The kind of audio session the page asks for, where the browser has one
 * (navigator.audioSession, Safari 16.4 and later). "playback" plays through
 * an iPhone's silent switch, which otherwise mutes Web Audio; it is asked
 * for only for someone who turned the tune on, and given back ("auto") when
 * they turn it off (decision 0955).
 */
export function audioSessionType(tuneOn: boolean): "playback" | "auto" {
  return tuneOn ? "playback" : "auto";
}

/** What reduced motion turns off: the rising notes and the fades. The line still changes. */
export function effectsFor(reducedMotion: boolean): { risingNotes: boolean; fades: boolean } {
  return { risingNotes: !reducedMotion, fades: !reducedMotion };
}

/** The little note that rises from the mark at each note of the tune. */
export function noteGlyph(n: number): string {
  return n % 3 === 2 ? "♫" : "♪";
}

/** A reply's part, as far as this file needs it. */
type PartLike = { kind: string; steps?: readonly { kind: string; running: boolean }[] };

/**
 * Whether a reply still being written waits at its foot: it has no words
 * yet, and either nothing has come at all or the model is only thinking.
 * Then the turning mark at the foot sings or rotates its words, and the
 * thinking box above it keeps its own line. The first words, a tool call,
 * or the end of the turn stop it.
 */
export function waitsAtFoot(parts: readonly PartLike[]): boolean {
  if (parts.some((p) => p.kind === "text")) return false;
  if (parts.length === 0) return true;
  const last = parts[parts.length - 1];
  if (parts.length !== 1 || last.kind !== "steps" || !last.steps || last.steps.length === 0) return false;
  return last.steps.every((s) => s.kind === "thinking") && last.steps[last.steps.length - 1].running;
}
