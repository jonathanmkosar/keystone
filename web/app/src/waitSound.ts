// The tune of a song sung while Keystone works (P10-12), played with the Web
// Audio API: a soft bell-like voice, a triangle with a quieter sine an octave
// above it and a short envelope, and for a sleigh song a light tick of noise
// on each beat. Every sound is made here, in the browser: no audio file,
// nothing fetched.
//
// One AudioContext for the page, made or resumed only inside a gesture: the
// send, or the speaker button (wakeSound). A browser lets a page start
// sound only after the person has done something on it, and Keystone holds
// itself to the same: the tune never starts on its own when a page loads.
// Whether it may play at all is soundMayPlay in waiting.ts. On an iPhone
// (decision 0955) the wake also starts one silent sample, which iOS needs
// to unlock a page's sound, and for someone with the tune on asks for an
// audio session that plays through the silent switch; a context woken that
// way and held back by iOS is asked to resume again at each word.

import { audioSessionType, voiceGain } from "./waiting";

let context: AudioContext | undefined;
let gestured = false;

/** Safari's audio session (16.4 and later); absent everywhere else. */
type WithSession = Navigator & { audioSession?: { type: string } };

/**
 * Asks for an audio session that plays through an iPhone's silent switch
 * while the person has the tune on, and gives it back when they turn it
 * off. Only where the browser has one; nothing happens elsewhere.
 */
export function setPlayback(tuneOn: boolean): void {
  try {
    const session = (navigator as WithSession).audioSession;
    if (session && "type" in session) session.type = audioSessionType(tuneOn);
  } catch {
    // A browser that refuses the type plays as it would have.
  }
}

/**
 * Called inside a gesture. Marks that one happened and, when make is true
 * (the person has the tune on, or the settings are not read yet), makes the
 * page's AudioContext or resumes it, and starts one silent sample: iOS
 * unlocks a page's sound only for a sound started in the gesture itself.
 * playback says the person's tune is known to be on, so the session may
 * play through the silent switch (setPlayback). Nothing audible is played.
 */
export function wakeSound(make: boolean, playback = false): void {
  gestured = true;
  if (!make && !context) return;
  try {
    if (playback) setPlayback(true);
    context ??= new AudioContext();
    if (context.state !== "running") void context.resume().catch(() => undefined);
    const quiet = context.createBuffer(1, 1, context.sampleRate);
    const src = context.createBufferSource();
    src.buffer = quiet;
    src.connect(context.destination);
    src.start(0);
  } catch {
    // No Web Audio here: the song is still sung, without its tune.
  }
}

/** Whether a gesture has woken the sound since the page loaded. */
export function hadGesture(): boolean {
  return gestured;
}

/** A tune being played for one wait. stop silences it at once. */
export type Voice = {
  /** Plays notes, each at its start in seconds from now and for its length in seconds, and a bell tap at each tick, in seconds from now. */
  play: (notes: readonly { hz: number; at: number; length: number }[], ticks: readonly number[]) => void;
  stop: () => void;
};

let noise: AudioBuffer | undefined;

/** A tenth of a second of white noise, made once, for the sleigh bells. */
function noiseOf(ctx: AudioContext): AudioBuffer {
  if (noise && noise.sampleRate === ctx.sampleRate) return noise;
  const buf = ctx.createBuffer(1, Math.floor(ctx.sampleRate * 0.1), ctx.sampleRate);
  const data = buf.getChannelData(0);
  for (let i = 0; i < data.length; i++) data[i] = Math.random() * 2 - 1;
  noise = buf;
  return buf;
}

/**
 * A voice for one wait, at a volume from 0 to 1, or undefined when the
 * page's AudioContext is not running: it was never woken by a gesture, or
 * the browser has it suspended.
 */
export function startVoice(volume: number): Voice | undefined {
  const ctx = context;
  if (!ctx || volume <= 0) return undefined;
  if (ctx.state !== "running") {
    // iOS may hold a woken context back ("suspended", or "interrupted" by a
    // call or another app); asking again costs nothing, and the next word
    // tries once more.
    void ctx.resume().catch(() => undefined);
    return undefined;
  }
  // Only someone with the tune on gets here: their sound plays through the silent switch.
  setPlayback(true);
  const master = ctx.createGain();
  master.gain.value = voiceGain(volume);
  master.connect(ctx.destination);
  const sources: AudioScheduledSourceNode[] = [];
  let stopped = false;

  function bell(hz: number, at: number, length: number) {
    const t = ctx!.currentTime + Math.max(0, at);
    const ring = Math.max(0.25, Math.min(length * 0.95, 1.6));
    const env = ctx!.createGain();
    env.gain.setValueAtTime(0.0001, t);
    env.gain.linearRampToValueAtTime(0.9, t + 0.012);
    env.gain.exponentialRampToValueAtTime(0.0001, t + ring);
    env.connect(master);
    const body = ctx!.createOscillator();
    body.type = "triangle";
    body.frequency.value = hz;
    body.connect(env);
    const shine = ctx!.createOscillator();
    shine.type = "sine";
    shine.frequency.value = hz * 2;
    const shineGain = ctx!.createGain();
    shineGain.gain.value = 0.25;
    shine.connect(shineGain);
    shineGain.connect(env);
    for (const o of [body, shine]) {
      o.start(t);
      o.stop(t + ring + 0.05);
      sources.push(o);
    }
  }

  function tick(at: number) {
    const t = ctx!.currentTime + Math.max(0, at);
    const src = ctx!.createBufferSource();
    src.buffer = noiseOf(ctx!);
    const high = ctx!.createBiquadFilter();
    high.type = "highpass";
    high.frequency.value = 6500;
    const env = ctx!.createGain();
    env.gain.setValueAtTime(0.18, t);
    env.gain.exponentialRampToValueAtTime(0.0001, t + 0.07);
    src.connect(high);
    high.connect(env);
    env.connect(master);
    src.start(t);
    src.stop(t + 0.1);
    sources.push(src);
  }

  return {
    play(notes, ticks) {
      if (stopped) return;
      for (const n of notes) bell(n.hz, n.at, n.length);
      for (const at of ticks) tick(at);
      // Keep the list short: what has finished is let go.
      if (sources.length > 400) sources.splice(0, sources.length - 400);
    },
    stop() {
      if (stopped) return;
      stopped = true;
      const now = ctx.currentTime;
      master.gain.cancelScheduledValues(now);
      master.gain.setValueAtTime(master.gain.value, now);
      master.gain.linearRampToValueAtTime(0, now + 0.04);
      for (const s of sources) {
        try {
          s.stop(now + 0.05);
        } catch {
          // Already stopped.
        }
      }
      window.setTimeout(() => master.disconnect(), 200);
    },
  };
}
