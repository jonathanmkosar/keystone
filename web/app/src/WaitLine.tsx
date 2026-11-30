import { Fragment, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { listSettings, setSetting } from "./api";
import { Icon } from "./Icon";
import { SpinMark } from "./Spinner";
import { waitSongs } from "./waitSongs";
import {
  chosenSongs,
  effectsFor,
  fallbackWord,
  frequencyOf,
  momentAt,
  noteGlyph,
  readSongs,
  readWaitSettings,
  resumeFrom,
  savedAfter,
  soundMayPlay,
  styleNow,
  wordAt,
  type Moment,
  type Position,
  type Saved,
  type Song,
  type WaitSettings,
} from "./waiting";
import { hadGesture, setPlayback, startVoice, wakeSound, type Voice } from "./waitSound";
import "./wait.css";

// The turning mark while a reply has no words yet (P10-12): beside it the
// waiting words rotate, or Keystone sings a public-domain song a line at a
// time, the word being sung lit in copper and small notes rising from the
// mark on the beat, with the tune played softly if the person turned it on.
// What it shows is worked out in waiting.ts, which has the tests; this file
// draws it. A screen reader hears only "Keystone is working": the words and
// the lyrics are hidden from it, and nothing announces each word.

// ---------------------------------------------------------------------------
// The settings, read through the settings route and kept for a few seconds,
// so a wait shows its words at once and a change in Settings is soon seen.
// ---------------------------------------------------------------------------

let known: WaitSettings | undefined;
let readAt = 0;
let reading = false;
const freshFor = 10_000;
const watchers = new Set<() => void>();

function subscribe(fn: () => void): () => void {
  watchers.add(fn);
  return () => watchers.delete(fn);
}

function notify() {
  for (const w of watchers) w();
}

/** Reads the waiting settings, unless they were read a moment ago. The composer calls it when it opens. */
export function loadWaitSettings(): void {
  if (reading || Date.now() - readAt < freshFor) return;
  reading = true;
  listSettings()
    .then(
      (r) => {
        known = readWaitSettings(r.settings);
        readAt = Date.now();
        notify();
      },
      () => undefined, // No settings: the line says "Thinking".
    )
    .finally(() => {
      reading = false;
    });
}

/**
 * Called by the composer's send, inside the send's own click or key press:
 * the one moment a browser lets a page start sound. It makes the page's
 * AudioContext ready when the person has the tune on (or the settings are
 * not read yet), and plays nothing.
 */
export function wakeWaitSound(): void {
  const s = known;
  loadWaitSettings();
  const tuneOn = s !== undefined && s.sound && s.volume > 0 && styleNow(s, new Date()) === "songs";
  // The silent switch is played through only for someone known to have the tune on.
  wakeSound(s === undefined || tuneOn, tuneOn);
}

/** Every song of waitSongs.ts that reads; the tests make sure that is all of them. */
const allSongs = readSongs(waitSongs);

// ---------------------------------------------------------------------------
// Where the song was left, kept in this browser alone.
// ---------------------------------------------------------------------------

const keptKey = "keystone.wait.song";

function readKept(): unknown {
  try {
    const text = window.localStorage.getItem(keptKey);
    return text ? JSON.parse(text) : undefined;
  } catch {
    return undefined;
  }
}

function keep(saved: Saved | undefined) {
  if (!saved) return;
  try {
    window.localStorage.setItem(keptKey, JSON.stringify(saved));
  } catch {
    // A browser that keeps nothing starts each wait at the first line.
  }
}

const reducedQuery = "(prefers-reduced-motion: reduce)";

function useReducedMotion(): boolean {
  return useSyncExternalStore(
    (fn) => {
      const m = window.matchMedia?.(reducedQuery);
      m?.addEventListener("change", fn);
      return () => m?.removeEventListener("change", fn);
    },
    () => window.matchMedia?.(reducedQuery).matches ?? false,
  );
}

// ---------------------------------------------------------------------------
// The line.
// ---------------------------------------------------------------------------

/** The turning mark at the foot of a reply with no words yet, and its waiting line. */
export function WaitSpinner() {
  const settings = useSyncExternalStore(subscribe, () => known);
  useEffect(() => loadWaitSettings(), []);
  // The wait's own clock and day, from when it began.
  const [started] = useState(() => performance.now());
  const [today] = useState(() => new Date());
  const songIds = settings?.songs.join(",") ?? "";
  const songs = useMemo(() => chosenSongs(allSongs, songIds.split(",")), [songIds]);
  const singing = settings !== undefined && styleNow(settings, today) === "songs" && songs.length > 0;
  return (
    <div className={singing ? "reply-spinner wait-spinner is-singing" : "reply-spinner wait-spinner"}>
      {singing ? <Singing settings={settings} songs={songs} started={started} /> : <Words words={settings?.words ?? [fallbackWord]} seconds={settings?.wordSeconds ?? 1} started={started} />}
    </div>
  );
}

/** The waiting words, one after another, each fading in. */
function Words({ words, seconds, started }: { words: string[]; seconds: number; started: number }) {
  const [i, setI] = useState(0);
  useEffect(() => {
    if (words.length < 2) return;
    const t = window.setInterval(() => setI(wordAt(words.length, seconds, performance.now() - started)), 200);
    return () => window.clearInterval(t);
  }, [words, seconds, started]);
  return (
    <div className="wait-status" role="status" aria-label="Keystone is working">
      <span className="wait-mark">
        <SpinMark size={28} />
      </span>
      <span className="wait-text" aria-hidden="true">
        <span key={i} className="wait-word">
          {words[i % words.length]}
        </span>
      </span>
    </div>
  );
}

/** A note rising from the mark. drift picks one of three paths, so they do not stack. */
type Rising = { id: number; glyph: string; drift: number };

let risingId = 0;

/** Seconds a beat lasts, for a song at a tempo. */
const beatSeconds = (song: Song, tempo: number) => 60 / (song.bpm * tempo);

/** The song, a line at a time, the word being sung lit, and its speaker button. */
function Singing({ settings, songs, started }: { settings: WaitSettings; songs: Song[]; started: number }) {
  const effects = effectsFor(useReducedMotion());
  const tempo = settings.tempo;
  // Where this wait starts: the line after the one the last wait showed.
  const [start] = useState<Position>(() => resumeFrom(readKept(), songs));
  const now = () => momentAt(songs, start, performance.now() - started, tempo);
  const [m, setM] = useState<Moment>(now);
  const [rising, setRising] = useState<Rising[]>([]);
  const [soundOn, setSoundOn] = useState(settings.sound);
  // A page hidden during the wait stays silent until the wait ends.
  const [hidden, setHidden] = useState(() => document.visibilityState === "hidden");
  const voice = useRef<Voice | undefined>(undefined);
  const played = useRef("");
  const shown = useRef<Position>(m.pos);
  shown.current = m.pos;

  // The clock. The frame only redraws when the line, the word or the note
  // changes, and a hidden page's frames stop, as its tune does.
  useEffect(() => {
    let frame = 0;
    const tick = () => {
      const next = momentAt(songs, start, performance.now() - started, tempo);
      setM((prev) => (prev.pos.song === next.pos.song && prev.pos.line === next.pos.line && prev.word === next.word && prev.note === next.note ? prev : next));
      frame = window.requestAnimationFrame(tick);
    };
    frame = window.requestAnimationFrame(tick);
    return () => window.cancelAnimationFrame(frame);
  }, [songs, start, started, tempo]);

  useEffect(() => {
    const seen = () => {
      if (document.visibilityState === "hidden") setHidden(true);
    };
    document.addEventListener("visibilitychange", seen);
    return () => document.removeEventListener("visibilitychange", seen);
  }, []);

  // When the wait ends (the first words, a tool, the end of the turn, or
  // the chat closed), the tune stops and the next line is kept for the next.
  useEffect(
    () => () => {
      voice.current?.stop();
      voice.current = undefined;
      keep(savedAfter(songs, shown.current));
    },
    [songs],
  );

  const song = songs[m.pos.song];
  const line = song.lines[m.pos.line];

  // A note rises from the mark on each note that falls on the beat.
  useEffect(() => {
    if (!effects.risingNotes || m.note < 0) return;
    const n = line.notes[m.note];
    if (!n || Math.abs(n.start - Math.round(n.start)) > 0.01) return;
    const id = ++risingId;
    setRising((rs) => [...rs.slice(-7), { id, glyph: noteGlyph(id), drift: id % 3 }]);
  }, [m.note, m.pos.song, m.pos.line, effects.risingNotes, line]);

  // The tune: each line is played when the clock reaches it, from the beat
  // it is at, so a tune turned on halfway through a line joins it in step.
  const may = soundMayPlay({ setting: soundOn, singing: true, gestured: hadGesture(), hidden, waiting: true });
  useEffect(() => {
    if (!may) {
      voice.current?.stop();
      voice.current = undefined;
      played.current = "";
      return;
    }
    const key = `${m.pos.song}:${m.pos.line}`;
    if (played.current === key) return;
    voice.current ??= startVoice(settings.volume);
    if (!voice.current) return; // Not running yet: tried again at the next word.
    played.current = key;
    const at = momentAt(songs, start, performance.now() - started, tempo);
    const s = songs[at.pos.song];
    const l = s.lines[at.pos.line];
    const spb = beatSeconds(s, tempo);
    // A note that began a moment ago, in the frame it took to see the line, still plays.
    const late = 0.15 / spb;
    const notes = l.notes.filter((n) => n.start >= at.beat - late).map((n) => ({ hz: frequencyOf(n.midi), at: Math.max(0, (n.start - at.beat) * spb), length: n.beats * spb }));
    const ticks: number[] = [];
    if (s.bells) for (let b = Math.ceil(at.beat - late); b < l.beats; b++) ticks.push(Math.max(0, (b - at.beat) * spb));
    voice.current.play(notes, ticks);
  }, [may, m.pos.song, m.pos.line, m.word, settings.volume, songs, start, started, tempo]);

  function toggle() {
    const on = !soundOn;
    // The press is a gesture: the one time the sound may be woken, and on
    // an iPhone the time to ask to play through the silent switch. Off
    // gives the switch back.
    if (on) wakeSound(true, true);
    else setPlayback(false);
    setSoundOn(on);
    if (known) known = { ...known, sound: on };
    // The choice is the person's setting, so it holds on their next wait and in their other browsers.
    void setSetting("interface.wait_sound", on ? "true" : "false").catch(() => undefined);
  }

  return (
    <>
      <div className="wait-status" role="status" aria-label="Keystone is working">
        <span className="wait-mark">
          <SpinMark size={28} />
          {rising.map((r) => (
            <span key={r.id} className={`wait-note wait-drift-${r.drift}`} aria-hidden="true" onAnimationEnd={() => setRising((rs) => rs.filter((x) => x.id !== r.id))}>
              {r.glyph}
            </span>
          ))}
        </span>
        <span key={`${m.pos.song}:${m.pos.line}`} className={effects.fades ? "wait-text wait-lyric" : "wait-text"} aria-hidden="true">
          {line.words.map((w, i) => (
            <Fragment key={i}>
              {i > 0 && " "}
              <span className={i < m.word ? "wait-w is-sung" : i === m.word ? "wait-w is-lit" : "wait-w"}>{w.text}</span>
            </Fragment>
          ))}
        </span>
      </div>
      <button type="button" className={soundOn ? "wait-sound is-on" : "wait-sound"} aria-pressed={soundOn} aria-label="Play the tune" title={soundOn ? "Mute the tune" : "Play the tune"} onClick={toggle}>
        <Icon name={soundOn ? "speaker" : "speakerOff"} size={20} />
      </button>
    </>
  );
}
