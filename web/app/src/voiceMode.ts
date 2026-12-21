// Voice mode (P10-02): a spoken conversation. The person speaks, sees what
// was heard in the box, the composer sends it as an ordinary message, and
// the reply is spoken as it arrives.
//
// This file is the machine. It has no imports, so Node's own test runner
// loads it as it is (web/app/test/voiceMode.test.ts, decision 0501). The
// browser's recognizer and voice, a clock and the settings are given to it,
// and it calls out in three ways only: to put heard words into the box, to
// ask the composer to send the box, and to say its view changed. It is given
// no way to reach the network and no way to answer an approval card: while a
// card waits it does not listen (decision 1067).
//
// The provider is the browser, on the device first (decision 1065). Fixed
// rule 3 holds for speech (decision 1066): in a chat held for sensitive
// content it listens only when the browser recognizes on the device, and a
// reply is only ever spoken by a voice on the device. A recognizer that sends
// audio to the browser's maker is opened only once the server has said, since
// the turn last took a step, that the chat is not held.

/** Where voice mode is. */
export type VoicePhase = "off" | "listening" | "replying" | "speaking" | "paused";

/** What the round control does when pressed. */
export type VoiceAction = "pause" | "resume" | "interrupt";

/** What the screen draws. */
export type VoiceView = {
  /** The browser can listen on this page. */
  available: boolean;
  /** Why it cannot, for a person. Empty when it can. */
  reason: string;
  /** Voice mode is on. */
  on: boolean;
  phase: VoicePhase;
  /** The browser said it has started listening. */
  started: boolean;
  /** Words still being heard, not yet in the box. Always empty when voice.interim is off. */
  interim: string;
  /** What the person is told: the state, or why it paused. */
  message: string;
  /** The message is an error. */
  problem: boolean;
  /** What the round control does now. */
  action: VoiceAction;
};

/** One alternative of a recognition result, as the browser gives it. */
export type Alternative = { readonly transcript: string };

/** One result: final once the browser will not change it again. */
export type RecognitionResult = { readonly isFinal: boolean; readonly length: number; readonly [index: number]: Alternative };

/** The browser's result event: every result of the session so far. */
export type ResultEvent = {
  readonly resultIndex: number;
  readonly results: { readonly length: number; readonly [index: number]: RecognitionResult };
};

/** The browser's error event. */
export type RecognitionError = { readonly error: string };

/**
 * The part of the browser's SpeechRecognition the machine uses: the same
 * shape dictation is given (dictation.ts). A transcriber on the owner's own
 * gateway would be another thing of this shape (decision 1065); none is built.
 */
export interface Recognizer {
  lang: string;
  continuous: boolean;
  interimResults: boolean;
  maxAlternatives: number;
  onstart: (() => void) | null;
  onresult: ((e: ResultEvent) => void) | null;
  onerror: ((e: RecognitionError) => void) | null;
  onend: (() => void) | null;
  start(): void;
  stop(): void;
  abort(): void;
}

/** A voice the browser can speak with. */
export type Voice = {
  name: string;
  /** Its language tag, such as en-US. */
  lang: string;
  /** It speaks on the device: the words it is given go nowhere else. */
  local: boolean;
  /** The device's own choice for its language. */
  default: boolean;
};

/**
 * The part of the browser's speech synthesis the machine uses. A speech
 * model on the owner's own gateway would be another thing of this shape.
 */
export interface Speaker {
  voices(): Voice[];
  /** Called inside the press that starts voice mode: a phone's browser lets a page speak only once a press has. */
  prime(): void;
  /** Speaks text. One of end and error is called once, unless cancel came first. */
  speak(text: string, how: { voice: string; lang: string; rate: number }, on: { start(): void; end(): void; error(code: string): void }): void;
  /** Stops speaking at once and forgets what was waiting. */
  cancel(): void;
}

/** Runs fn after ms milliseconds, and the answer cancels it; now is the time in milliseconds. */
export type Clock = { after(ms: number, fn: () => void): () => void; now(): number };

/** The voice settings voice mode reads, from GET /api/v1/settings (settings/voice.json). */
export type VoiceModeSettings = {
  /** voice.mode: the composer has the voice mode button. */
  mode: boolean;
  /** voice.language: a language tag, or empty for the browser's own. */
  language: string;
  /** voice.interim: the words still being heard are shown. */
  interim: boolean;
  /** voice.mode_pause: how long a pause in the speech sends the message. */
  pauseMs: number;
  /** voice.mode_interrupt: speaking over a spoken reply stops it. */
  interrupt: boolean;
  /** voice.mode_idle: how long it listens to silence before it pauses. 0 is no limit. */
  idleMs: number;
  /** voice.mode_on_device: the browser is asked to recognize on the device where it can. */
  onDevice: boolean;
  /** voice.speak_voice: the name of the voice, or empty for the device's own. */
  voice: string;
  /** voice.speak_rate: 1 is the voice's own speed. */
  rate: number;
  /** voice.mode_start_wait: how long it waits for the voice, or a sent message's turn, to start. */
  startWaitMs: number;
};

const units: Record<string, number> = { ns: 1e-6, us: 1e-3, "µs": 1e-3, "μs": 1e-3, ms: 1, s: 1000, m: 60_000, h: 3_600_000 };

/** A Go duration, such as 2m or 1.8s, in milliseconds; undefined when it is not one. */
export function durationMs(text: string): number | undefined {
  const t = text.trim();
  if (t === "0") return 0;
  if (t === "") return undefined;
  const part = /(\d+(?:\.\d*)?|\.\d+)(ns|us|µs|μs|ms|s|m|h)/y;
  let ms = 0;
  let at = 0;
  while (at < t.length) {
    part.lastIndex = at;
    const m = part.exec(t);
    if (!m) return undefined;
    ms += Number(m[1]) * units[m[2]];
    at = part.lastIndex;
  }
  return ms;
}

/** A length of time in words: "2 minutes", "90 seconds". */
export function durationWords(ms: number): string {
  const plural = (n: number, unit: string) => `${n} ${unit}${n === 1 ? "" : "s"}`;
  if (ms >= 60_000 && ms % 60_000 === 0) return plural(ms / 60_000, "minute");
  return plural(Math.round(ms / 100) / 10, "second");
}

/** The slowest and the fastest a voice is asked to speak; 1 is its own speed. */
export const rateLimits = { low: 0.5, high: 2 };

/**
 * The settings voice mode reads out of the settings route's list, or
 * undefined when one is missing or does not read as its type. The composer
 * then draws no voice mode button: the values live in the registry, never here.
 */
export function readVoiceModeSettings(list: readonly { key: string; value: string }[]): VoiceModeSettings | undefined {
  const value = (key: string) => list.find((s) => s.key === key)?.value;
  const bool = (key: string) => {
    const v = value(key);
    return v === "true" ? true : v === "false" ? false : undefined;
  };
  const mode = bool("voice.mode");
  const interim = bool("voice.interim");
  const interrupt = bool("voice.mode_interrupt");
  const onDevice = bool("voice.mode_on_device");
  const language = value("voice.language");
  const voice = value("voice.speak_voice");
  const pauseMs = durationMs(value("voice.mode_pause") ?? "");
  const idleMs = durationMs(value("voice.mode_idle") ?? "");
  const startWaitMs = durationMs(value("voice.mode_start_wait") ?? "");
  const rateText = (value("voice.speak_rate") ?? "").trim();
  const rate = rateText === "" ? NaN : Number(rateText);
  if (mode === undefined || interim === undefined || interrupt === undefined || onDevice === undefined) return undefined;
  if (language === undefined || voice === undefined || pauseMs === undefined || idleMs === undefined || startWaitMs === undefined || !Number.isFinite(rate)) return undefined;
  return {
    mode,
    language: language.trim(),
    interim,
    pauseMs,
    interrupt,
    idleMs,
    onDevice,
    voice: voice.trim(),
    rate: Math.max(rateLimits.low, Math.min(rateLimits.high, rate)),
    startWaitMs,
  };
}

/**
 * The voice a reply is spoken with: only ever one on the device, so a
 * reply's words go nowhere else (decision 1066). The one named, when the
 * device has it; else the device's own for the language, then any of the
 * language, then of its first part ("en"), then the device's default.
 * Undefined when the device has no voice of its own.
 */
export function pickVoice(voices: readonly Voice[], named: string, language: string): Voice | undefined {
  const own = voices.filter((v) => v.local);
  if (own.length === 0) return undefined;
  const want = named.trim().toLowerCase();
  if (want) {
    const by = own.find((v) => v.name.toLowerCase() === want);
    if (by) return by;
  }
  const tag = language.trim().toLowerCase().replace("_", "-");
  const first = tag.split("-")[0];
  const of = (v: Voice) => v.lang.toLowerCase().replace("_", "-");
  const best = (list: Voice[]) => list.find((v) => v.default) ?? list[0];
  if (tag) {
    const exact = own.filter((v) => of(v) === tag);
    if (exact.length > 0) return best(exact);
    const near = own.filter((v) => of(v).split("-")[0] === first);
    if (near.length > 0) return best(near);
  }
  return best(own);
}

/** One block of a message or of the reply being written, as far as voice mode reads it. */
export type SpokenBlock = { type: string; text?: string };

/**
 * The words of a turn's reply so far: the text of the assistant messages
 * the turn has written, then of the reply being written. Thinking, tool
 * calls and tool results are not words of the reply and are never spoken.
 * A piece of text that is whole (its message is written, or another block
 * follows it) ends with a blank line, so its last sentence is said without
 * waiting for the words after a tool has run.
 */
export function replyText(written: readonly { role: string; blocks: readonly SpokenBlock[] }[], draft: readonly SpokenBlock[]): string {
  let text = "";
  for (const m of written) {
    if (m.role !== "assistant") continue;
    for (const b of m.blocks) if (b.type === "text" && b.text) text += `${b.text}\n\n`;
  }
  draft.forEach((b, i) => {
    if (b.type === "text" && b.text) text += i < draft.length - 1 ? `${b.text}\n\n` : b.text;
  });
  return text;
}

/** What is said in place of a block of code. */
export const codeWords = "Code, shown on the screen.";

/**
 * A piece of a reply as it is said aloud: its marks are taken out and its
 * words kept. A block of code is not read: it is on the screen.
 */
export function speakable(markdown: string): string {
  let s = markdown;
  s = s.replace(/```[\s\S]*?(?:```|$)/g, ` ${codeWords} `);
  s = s.replace(/!\[([^\]]*)\]\([^)]*\)/g, "$1"); // a picture: its words
  s = s.replace(/\[([^\]]+)\]\([^)]*\)/g, "$1"); // a link: its words
  s = s.replace(/<https?:\/\/[^>\s]+>/g, "a link");
  s = s.replace(/https?:\/\/\S+/g, "a link");
  s = s.replace(/<\/?[a-zA-Z][^>]*>/g, " ");
  s = s
    .split("\n")
    .map((line) => {
      let l = line;
      if (/^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$/.test(l)) return ""; // a table's rule
      if (/^\s*([-*_])(\s*\1){2,}\s*$/.test(l)) return ""; // a rule across the page
      if (/^\s*\|.*\|\s*$/.test(l)) l = l.trim().replace(/^\|/, "").replace(/\|$/, "").split("|").map((c) => c.trim()).filter(Boolean).join(", ") + ".";
      l = l.replace(/^\s{0,3}#{1,6}\s+(.*?)\s*#*\s*$/, (_, t: string) => (/[.!?:]$/.test(t) ? t : `${t}.`)); // a heading is a sentence
      l = l.replace(/^\s*>+\s?/, ""); // a quote
      l = l.replace(/^\s*[-*+]\s+(\[[ xX]\]\s+)?/, ""); // a list's mark
      return l;
    })
    .join("\n");
  s = s.replace(/`([^`]*)`/g, "$1");
  s = s.replace(/(\*\*|__)(.*?)\1/g, "$2");
  s = s.replace(/(^|[\s(])([*_])([^*_\n]+)\2(?=$|[\s).,;:!?])/gm, "$1$3");
  s = s.replace(/~~(.*?)~~/g, "$1");
  s = s.replace(/[*_#`~]+/g, " ");
  return s.replace(/\s+/g, " ").trim();
}

/** The longest piece spoken at one go, in characters: short, so an interruption is quick. */
export const chunkChars = 220;

/** Whether the text up to a point ends inside a block of code that has not closed. */
function inCode(text: string, to: number): boolean {
  let n = 0;
  let at = text.indexOf("```");
  while (at >= 0 && at < to) {
    n++;
    at = text.indexOf("```", at + 3);
  }
  return n % 2 === 1;
}

/**
 * The next piece of a reply to say: from a point in its text to the end of
 * the last whole sentence that has arrived, at most chunkChars long where a
 * sentence ends that soon. While the reply is still arriving (done false)
 * an unfinished sentence and an unclosed block of code wait; once it has
 * ended everything left is said. Null when there is nothing to say yet.
 */
export function nextChunk(text: string, from: number, done: boolean): { say: string; to: number } | null {
  const start = Math.max(0, Math.min(from, text.length));
  if (text.slice(start).trim() === "") return null;
  const ends: number[] = [];
  const mark = /[.!?…:]["'”’)\]]*(?=\s)|\n+/g;
  mark.lastIndex = start;
  for (let m = mark.exec(text); m; m = mark.exec(text)) {
    const to = m.index + m[0].length;
    // Four characters or more: a list's number, "1.", is not a sentence.
    if (to > start && !inCode(text, to) && text.slice(start, to).trim().length >= 4) ends.push(to);
  }
  if (done && !ends.includes(text.length)) ends.push(text.length);
  if (ends.length === 0) return null;
  let to = ends[0];
  for (const e of ends) if (e - start <= chunkChars) to = e;
  return { say: speakable(text.slice(start, to)), to };
}

/** The words of a phrase, in small letters, without its marks. */
export function wordsOf(text: string): string[] {
  return text.toLowerCase().match(/[\p{L}\p{N}]+(?:['’][\p{L}]+)?/gu) ?? [];
}

/**
 * Whether what was heard while a reply is spoken is the reply itself, come
 * back through the microphone: most of the heard words are words the voice
 * has just said.
 */
export function isEcho(heard: string, spoken: string): boolean {
  const h = wordsOf(heard);
  if (h.length === 0) return true;
  const said = new Set(wordsOf(spoken));
  return h.filter((w) => said.has(w)).length / h.length >= 0.6;
}

const stops = new Set(["stop", "wait", "pause", "quiet", "enough", "hold"]);
const fillers = new Set(["on", "ok", "okay", "please", "keystone", "hey", "it", "there", "now", "talking"]);

/** Whether a phrase only asks the voice to stop: "stop", "wait", "hold on". It is not kept as a message. */
export function onlyStops(heard: string): boolean {
  const h = wordsOf(heard);
  return h.some((w) => stops.has(w)) && h.every((w) => stops.has(w) || fillers.has(w));
}

/** Every sentence voice mode says on the screen, and the one it says aloud. */
export const words = {
  enterLabel: "Start voice mode",
  leaveLabel: "Leave voice mode",
  unavailableLabel: "Voice mode is not available",
  pauseLabel: "Pause listening",
  resumeLabel: "Start listening",
  interruptLabel: "Interrupt the reply",
  where: "You speak, the message is sent after a pause, and the reply is spoken by this device's own voice. Where the browser cannot recognize speech on the device, what you say goes to the browser maker's speech service.",
  waiting: "Waiting for the microphone…",
  listening: "Listening. Pause and your message is sent.",
  heardWaiting: "Heard. It is sent when the reply ends.",
  sending: "Sending…",
  replying: "Waiting for the reply…",
  replyingUnspoken: "Waiting for the reply. This device has no voice of its own, so it is shown and not spoken.",
  speaking: "Speaking. Tap the microphone to interrupt.",
  speakingOpen: "Speaking. Tap the microphone or speak to interrupt.",
  paused: "Paused. Tap the microphone to speak.",
  tap: "Tap the microphone to speak.",
  typed: "Paused because you typed in the box. Send when you are ready, or tap the microphone to speak.",
  unsure: "Keystone could not tell whether this chat holds sensitive content, and this browser sends speech to its maker to be recognized. Voice mode does not listen here for now: tap the microphone to try again, or type your message.",
  cards: "Keystone needs your answer on the card above. Voice mode never answers a card.",
  cardsAloud: "Keystone needs your answer on the screen.",
  held: "This chat holds sensitive content, and this browser sends speech to its maker to be recognized. Voice mode does not listen here: type your message. Replies are still spoken, by this device's own voice.",
  notSent: "The message was not sent. It is still in the box.",
  failed: "The reply failed. What went wrong is on the screen.",
  voiceFailed: "The voice did not start, so the reply is shown and not spoken. Tap the microphone and try again.",
  stopped: "Listening stopped. Tap the microphone to try again.",
  unsupported: "This browser cannot turn speech into text, so voice mode cannot listen. Try Chrome, Edge or Safari.",
  insecure: "Voice mode needs a secure address: https, or this computer's own.",
  idle: (ms: number) => `Paused after ${durationWords(ms)} of silence. Tap the microphone to speak.`,
};

/** The sentence for one of the browser's listening errors. */
export function errorWords(code: string, language: string): string {
  switch (code) {
    case "not-allowed":
      return "Microphone permission was refused. Allow the microphone for this site in the browser, then tap the microphone.";
    case "audio-capture":
      return "No microphone is available.";
    case "network":
      return "The speech service could not be reached.";
    case "service-not-allowed":
      return "This browser blocked speech recognition.";
    case "language-not-supported":
      return `This browser cannot recognize ${language ? `the language “${language}”` : "that language"}. Change voice.language in Settings.`;
  }
  return words.stopped;
}

/** What the screen tells the machine of the chat it is in, each time it changes. */
export type World = {
  /** The composer cannot send now: a turn is under way, or the chat is opening. */
  busy: boolean;
  /**
   * The chat's turn this page follows: its id once known, its reply's words so
   * far, how many steps it has taken (the blocks and tool results so far),
   * whether it has not ended, and whether it failed. Each step may have made
   * the chat held, since a tool's result may come from a sensitive space.
   */
  turn?: { key: string; text: string; steps: number; active: boolean; failed: boolean };
  /** How many approval cards wait for the person. */
  cards: number;
  /** The chat holds content from a sensitive space, as far as the page has read (fixed rule 3). */
  held: boolean;
};

export type VoiceModeOptions = {
  /** Makes the browser's recognizer, asked to work on the device when local is true; null when this browser has none. */
  make: ((local: boolean) => Recognizer) | null;
  /** Whether the browser can recognize speech on the device, in the language asked for, now. */
  local: () => boolean;
  /**
   * Asks the server afresh whether the chat holds content from a sensitive
   * space. The answer is undefined when it cannot be told, which counts as held.
   */
  ask: (answer: (held: boolean | undefined) => void) => void;
  /** The browser's voice, or null when it has none. */
  speaker: Speaker | null;
  /** The page is a secure context, which the browser asks for the microphone. */
  secure: boolean;
  settings: VoiceModeSettings;
  /** The browser's language, used when voice.language is empty. */
  browserLanguage: string;
  /** Puts heard words at the end of the box. */
  write: (words: string) => void;
  /** Asks the composer to send the box, by its own send action. */
  send: () => void;
  /** Told after the view changes. */
  changed: (view: VoiceView) => void;
  clock: Clock;
};

export type VoiceMode = {
  view(): VoiceView;
  /** The voice mode button: start it. Must be called inside the press, so the browser lets the page listen and speak. */
  enter(): void;
  /** Leave voice mode: stop listening and speaking at once. */
  leave(): void;
  /** The round control: pause or start listening, or interrupt the reply. */
  tap(): void;
  /** Stop the voice and listen. The turn goes on: only its Stop button stops it. */
  interrupt(): void;
  /** The chat changed: a turn, a card, the box, whether it is held. */
  sync(world: World): void;
  /** The person typed in the box while it listened. */
  typed(): void;
  /** The screen is going: stop without a word. */
  dispose(): void;
};

type Session = {
  rec: Recognizer;
  /** The browser was asked to recognize on the device. */
  local: boolean;
  /** message: the words are the person's message. barge: a reply is being spoken, and the words may be its echo. */
  mode: "message" | "barge";
  /** Results already dealt with. */
  done: number;
  /** Words heard and not final yet. */
  pending: string;
  /** The browser said it started. */
  began: boolean;
  /** When it was started. */
  at: number;
  /** The browser's reason for ending it, until its end event comes. */
  code: string;
};

type Why = "" | "you" | "typed" | "idle" | "error" | "tap" | "cards" | "held";

const hardErrors = ["not-allowed", "service-not-allowed", "audio-capture", "network", "language-not-supported"];

/** Makes the voice mode machine. One serves the whole page, whichever composer is on the screen. */
export function createVoiceMode(o: VoiceModeOptions): VoiceMode {
  const reason = !o.make ? words.unsupported : !o.secure ? words.insecure : "";
  let view: VoiceView = { available: reason === "", reason, on: false, phase: "off", started: false, interim: "", message: "", problem: false, action: "resume" };
  let world: World = { busy: false, cards: 0, held: false };
  let on = false;
  let session: Session | null = null;
  /** The person wants it to listen when it can: false once they pause. */
  let wantListen = false;
  /** Heard words are in the box and not sent yet. */
  let heard = false;
  /** The pause came while the composer could not send. */
  let sendWaiting = false;
  /** The box was sent and its turn has not been seen yet. */
  let awaiting = false;
  let turnOn = false;
  let turnKey = "";
  let turnText = "";
  let turnFailed = false;
  /** How much of the turn's text has been said. */
  let spokenTo = 0;
  /** The rest of this turn's reply is not spoken: the person interrupted it, or the voice failed. */
  let skip = false;
  let cardsHold = false;
  let cardsSaid = false;
  let why: Why = "";
  /** What is being said now. */
  let utter: { id: number; to: number; started: boolean } | null = null;
  let utterances = 0;
  /** The last two pieces said, to tell their echo from the person. */
  let said: string[] = [];
  /** This browser does not speak while it listens. */
  let halfDuplex = false;
  /** The voice did not start for this turn's reply. */
  let voiceBroke = false;
  let quickEnds = 0;
  /** The server said the chat is not held, and the turn has taken no step since it was asked. */
  let clear = false;
  /** The server's last answer said the chat is held. */
  let foundHeld = false;
  /** The server could not be asked: it is taken that the chat may be held. */
  let unsure = false;
  let asking = false;
  let asks = 0;
  /** It listens as soon as the server has answered. */
  let listenNext = false;
  let mark = "";
  const timers: Record<"pause" | "idle" | "await" | "start" | "ask", (() => void) | null> = { pause: null, idle: null, await: null, start: null, ask: null };

  const language = () => o.settings.language || o.browserLanguage;
  const voice = () => (o.speaker ? pickVoice(o.speaker.voices(), o.settings.voice, language()) : undefined);
  const isHeld = () => world.held || foundHeld;
  const mayListen = () => o.local() || (clear && !isHeld());
  /** The server's word is needed before listening: the recognizer would not be the device's, and nothing says yet whether the chat is held. */
  const mustAsk = () => !(o.local() && o.settings.onDevice) && !clear && !isHeld() && !unsure;
  const heldWords = () => (isHeld() ? words.held : words.unsure);

  function actionOf(phase: VoicePhase): VoiceAction {
    return phase === "listening" ? "pause" : phase === "replying" || phase === "speaking" ? "interrupt" : "resume";
  }

  function show(next: Partial<VoiceView>) {
    view = { ...view, ...next, on };
    view.action = actionOf(view.phase);
    o.changed(view);
  }

  function cancel(name: keyof typeof timers) {
    timers[name]?.();
    timers[name] = null;
  }

  function arm(name: keyof typeof timers, ms: number, fn: () => void) {
    cancel(name);
    timers[name] = o.clock.after(ms, () => {
      timers[name] = null;
      fn();
    });
  }

  /** What was read of the chat is out of date. */
  function forget() {
    clear = false;
    foundHeld = false;
    unsure = false;
    asking = false;
    asks++;
    cancel("ask");
  }

  function askHeld() {
    clear = false;
    unsure = false;
    asking = true;
    const id = ++asks;
    arm("ask", o.settings.startWaitMs, () => answered(id, undefined));
    o.ask((held) => answered(id, held));
  }

  function answered(id: number, held: boolean | undefined) {
    if (!on || !asking || id !== asks) return;
    asking = false;
    cancel("ask");
    foundHeld = held === true;
    clear = held === false;
    unsure = held === undefined;
    closeIfHeld();
    if (listenNext) listen();
    pump();
  }

  /** Fixed rule 3: a chat that is held, or may be, is listened to on the device or not at all. Words not yet in the box are dropped. */
  function closeIfHeld() {
    if (!session || session.local || !(isHeld() || unsure)) return;
    session.pending = "";
    closeSession(false);
    if (view.phase === "listening") pause("held", heldWords(), false);
    else if (view.phase === "speaking") show({ message: speakingWords() });
  }

  /** Closes the recognizer. With keep, a message's words still being heard go in the box as they stand. */
  function closeSession(keep: boolean) {
    const s = session;
    if (!s) return;
    session = null;
    if (keep && s.mode === "message" && s.pending) {
      o.write(s.pending);
      heard = true;
    }
    s.pending = "";
    try {
      s.rec.abort();
    } catch {
      // already stopped
    }
  }

  /** The new final phrases of a result event, and the words not final yet. */
  function read(s: Session, e: ResultEvent): { finals: string[]; interim: string } {
    const finals: string[] = [];
    let interim = "";
    let open = false; // a result before this one is not final yet
    for (let i = s.done; i < e.results.length; i++) {
      const r = e.results[i];
      const text = (r.length > 0 ? r[0].transcript : "").trim();
      if (r.isFinal && !open) {
        s.done = i + 1;
        if (text) finals.push(text);
      } else {
        open = true;
        if (text) interim = interim ? `${interim} ${text}` : text;
      }
    }
    return { finals, interim };
  }

  function listeningWords(): string {
    return sendWaiting ? words.heardWaiting : words.listening;
  }

  function messageResult(s: Session, e: ResultEvent) {
    const r = read(s, e);
    for (const f of r.finals) {
      o.write(f);
      heard = true;
    }
    s.pending = r.interim;
    quickEnds = 0;
    armIdle();
    // A pause is no new word for voice.mode_pause, final or not: some
    // browsers make nothing final until they are stopped.
    if (heard || s.pending) arm("pause", o.settings.pauseMs, trySend);
    show({ started: true, interim: o.settings.interim ? r.interim : "", message: listeningWords(), problem: false });
  }

  /** A result while a reply is spoken: its own echo is dropped, and the person's words interrupt it. */
  function bargeResult(s: Session, e: ResultEvent) {
    let text = "";
    for (let i = s.done; i < e.results.length; i++) {
      const r = e.results[i];
      const t = (r.length > 0 ? r[0].transcript : "").trim();
      if (t) text = text ? `${text} ${t}` : t;
    }
    if (!text) return;
    if (isEcho(text, said.join(" "))) {
      read(s, e); // what is final of the echo is dealt with: it is never the person's message
      return;
    }
    const stop = onlyStops(text);
    if (wordsOf(text).length < 2 && !stop) return; // one stray word is not an interruption
    interrupt();
    if (session !== s) return; // it could not go on listening: a card, or the chat is held
    if (stop) s.done = e.results.length; // "stop" stops the voice and is no message
    else messageResult(s, e);
  }

  function sessionOver(s: Session) {
    const code = s.code;
    session = null;
    if (s.mode === "barge") return; // the reply is spoken on without it
    if (s.pending) {
      o.write(s.pending);
      heard = true;
    }
    if (hardErrors.includes(code)) {
      pause("error", errorWords(code, language()), true);
      return;
    }
    // The browser ended it: silence, or its own limit. What was heard is
    // kept, and it listens again.
    quickEnds = o.clock.now() - s.at < 1000 ? quickEnds + 1 : 0;
    if (quickEnds >= 3) {
      pause("error", words.stopped, true);
      return;
    }
    if (!open("message")) {
      if (!mustAsk() && mayListen()) {
        pause("tap", words.tap, false);
        return;
      }
      const sends = timers.pause !== null || heard;
      listen(); // it asks first whether the chat is held, or says that it is
      if (sends && view.phase === "listening") arm("pause", o.settings.pauseMs, trySend);
      return;
    }
    if (heard && !timers.pause) arm("pause", o.settings.pauseMs, trySend);
    show({ started: false, interim: "" });
  }

  /** Opens the recognizer. False when it may not or cannot: the chat is held, or may be, and the browser does not recognize on the device, or the browser refused. */
  function open(mode: Session["mode"]): boolean {
    if (!o.make) return false;
    const sure = clear && !isHeld();
    const local = o.local() && (o.settings.onDevice || !sure);
    if (!local && !sure) return false; // fixed rule 3
    let rec: Recognizer;
    try {
      rec = o.make(local);
    } catch {
      return false;
    }
    const lang = language();
    if (lang) rec.lang = lang;
    rec.continuous = true;
    rec.interimResults = true;
    rec.maxAlternatives = 1;
    const s: Session = { rec, local, mode, done: 0, pending: "", began: false, at: o.clock.now(), code: "" };
    session = s;
    rec.onstart = () => {
      if (session !== s) return;
      s.began = true;
      // A problem said as it began to listen stays until a word is heard.
      if (s.mode === "message" && view.phase === "listening" && !view.started) show({ started: true, message: view.problem ? view.message : listeningWords() });
    };
    rec.onresult = (e) => {
      if (session !== s) return;
      if (s.mode === "barge") bargeResult(s, e);
      else messageResult(s, e);
    };
    rec.onerror = (e) => {
      if (session !== s) return;
      s.code = e.error;
      if (hardErrors.includes(e.error)) sessionOver(s); // its end event says nothing more
    };
    rec.onend = () => {
      if (session !== s) return;
      sessionOver(s);
    };
    try {
      rec.start();
    } catch {
      session = null;
      return false;
    }
    return true;
  }

  function armIdle() {
    cancel("idle");
    if (o.settings.idleMs <= 0) return;
    arm("idle", o.settings.idleMs, () => {
      if (view.phase !== "listening") return;
      if (heard || session?.pending) return; // words wait to be sent: the pause sends them
      pause("idle", words.idle(o.settings.idleMs), false);
    });
  }

  function pause(because: Why, message: string, problem: boolean) {
    cancel("pause");
    cancel("idle");
    sendWaiting = false;
    listenNext = false;
    closeSession(true);
    why = because;
    // After a card or in a held chat it listens again by itself when it may; otherwise the person starts it.
    if (because !== "cards" && because !== "held") wantListen = false;
    show({ phase: "paused", started: false, interim: "", message, problem });
  }

  function listen() {
    if (!on) return;
    cancel("pause");
    cancel("idle");
    if (cardsHold) {
      pause("cards", words.cards, false);
      return;
    }
    // One already open for an interruption goes on: the answer, if it is being waited for, closes it.
    const going = session !== null && session.mode === "barge" && (session.local || !(isHeld() || unsure));
    if (!going && mustAsk()) {
      closeSession(false);
      listenNext = true;
      why = "";
      show({ phase: "listening", started: false, interim: "", message: words.waiting, problem: false });
      if (!asking) askHeld();
      return;
    }
    listenNext = false;
    if (!going && !mayListen()) {
      pause("held", heldWords(), false);
      return;
    }
    if (session && going) {
      session.mode = "message"; // it was listening for an interruption: it goes on listening for the message
    } else {
      closeSession(false);
      if (!open("message")) {
        pause("tap", words.tap, false);
        return;
      }
    }
    why = "";
    const began = session?.began ?? false;
    show({ phase: "listening", started: began, interim: "", message: began ? listeningWords() : words.waiting, problem: false });
    armIdle();
  }

  /** The pause after speech: the box is sent, or waits for the reply under way to end. */
  function trySend() {
    if (!on || view.phase !== "listening") return;
    if (!heard && !session?.pending) return;
    if (world.busy || cardsHold) {
      sendWaiting = true;
      show({ message: words.heardWaiting });
      return;
    }
    sendNow();
  }

  function sendNow() {
    sendWaiting = false;
    listenNext = false;
    cancel("pause");
    cancel("idle");
    closeSession(true);
    if (!heard) {
      listen();
      return;
    }
    heard = false;
    awaiting = true;
    show({ phase: "replying", started: false, interim: "", message: words.sending, problem: false });
    o.send();
    armAwait();
  }

  /** A sent box's turn should begin soon; when the composer is idle and none has, it was not sent. */
  function armAwait() {
    arm("await", o.settings.startWaitMs, () => {
      if (!awaiting) return;
      if (world.busy) {
        armAwait();
        return;
      }
      awaiting = false;
      pause("error", words.notSent, true);
    });
  }

  /** A turn began in the chat, whoever sent its message: voice mode waits for its reply. */
  function turnBegan(fromItsStart: boolean) {
    skip = false;
    voiceBroke = false;
    turnFailed = false;
    awaiting = false;
    cancel("await");
    cancel("pause");
    cancel("idle");
    cancel("start");
    if (utter) {
      utterances++; // what it was saying of an earlier turn is over
      utter = null;
      o.speaker?.cancel();
    }
    sendWaiting = false;
    listenNext = false;
    heard = false; // the box went with the message
    spokenTo = fromItsStart ? 0 : turnText.length;
    said = [];
    closeSession(false);
    why = "";
    show({ phase: "replying", started: false, interim: "", message: voice() ? words.replying : words.replyingUnspoken, problem: false });
  }

  function speakingWords(): string {
    return session?.mode === "barge" ? words.speakingOpen : words.speaking;
  }

  /**
   * Whether the next piece must wait for the server's word on the chat. The
   * recognizer beside the voice hears the voice too, so no piece is said
   * beside one that is not the device's until the server, asked after the
   * piece began to be written, has said the chat is not held.
   */
  function askBeforeSaying(): boolean {
    if (!o.make || !o.settings.interrupt || halfDuplex || cardsHold || !mustAsk()) return false;
    if (!asking) askHeld();
    return true;
  }

  /** Says one piece. The recognizer is opened beside it, to hear an interruption, where it may be. */
  function say(text: string, to: number) {
    const v = voice();
    if (!o.speaker || !v) return;
    const id = ++utterances;
    utter = { id, to, started: false };
    said = [...said.slice(-1), text];
    if (o.settings.interrupt && !halfDuplex && !cardsHold && !session && mayListen()) open("barge");
    show({ phase: "speaking", started: false, interim: "", message: speakingWords(), problem: false });
    arm("start", o.settings.startWaitMs, () => late(id, text, to));
    o.speaker.speak(
      text,
      { voice: v.name, lang: v.lang, rate: o.settings.rate },
      {
        start: () => {
          if (utter?.id !== id) return;
          utter.started = true;
          cancel("start");
        },
        end: () => over(id, ""),
        error: (code) => over(id, code),
      },
    );
  }

  function over(id: number, code: string) {
    if (!utter || utter.id !== id) return;
    cancel("start");
    if (code !== "" && !utter.started) {
      // The browser would not speak: on a phone, until a press lets it.
      utter = null;
      voiceFailed();
      return;
    }
    spokenTo = Math.max(spokenTo, utter.to);
    utter = null;
    pump();
  }

  /** The voice did not start in time. */
  function late(id: number, text: string, to: number) {
    if (!utter || utter.id !== id || utter.started) return;
    utterances++;
    utter = null;
    o.speaker?.cancel();
    if (session?.mode === "barge" && !halfDuplex) {
      // This browser does not speak while it listens: say it again without listening, and from now on.
      halfDuplex = true;
      closeSession(false);
      say(text, to);
      return;
    }
    voiceFailed();
  }

  function voiceFailed() {
    skip = true;
    voiceBroke = true;
    closeSession(false);
    show({ phase: "replying", message: words.voiceFailed, problem: true });
    pump();
  }

  /** Says the next piece of the reply, or ends the reply's part once it is all said. */
  function pump() {
    if (!on || utter || awaiting) return;
    if (view.phase !== "replying" && view.phase !== "speaking") return;
    const done = !turnOn;
    if (!skip && voice()) {
      for (let c = nextChunk(turnText, spokenTo, done); c; c = nextChunk(turnText, spokenTo, done)) {
        if (c.say !== "") {
          if (askBeforeSaying()) return; // its answer comes back here
          say(c.say, c.to);
          return;
        }
        spokenTo = c.to; // marks only: nothing to say
      }
    }
    if (done) {
      endReply();
      return;
    }
    if (cardsHold) {
      if (!cardsSaid && !skip && voice()) {
        cardsSaid = true;
        say(words.cardsAloud, spokenTo);
        return;
      }
      closeSession(false);
      why = "cards";
      show({ phase: "paused", started: false, interim: "", message: words.cards, problem: false });
      return;
    }
    if (view.phase === "speaking") show({ phase: "replying", message: voice() ? words.replying : words.replyingUnspoken, problem: false });
  }

  function endReply() {
    closeSession(false);
    const failed = turnFailed;
    turnFailed = false;
    if (failed) {
      pause("error", words.failed, true);
      return;
    }
    const broke = voiceBroke;
    voiceBroke = false;
    if (wantListen) listen();
    else {
      why = "you";
      show({ phase: "paused", started: false, interim: "", message: words.paused, problem: false });
    }
    // The reply was not spoken: it says so until the next word is heard.
    if (broke && (view.phase === "listening" || why === "you")) show({ message: words.voiceFailed, problem: true });
  }

  function interrupt() {
    if (!on || (view.phase !== "replying" && view.phase !== "speaking")) return;
    cancel("start");
    utterances++;
    utter = null;
    o.speaker?.cancel();
    skip = true;
    awaiting = false;
    cancel("await");
    wantListen = true;
    listen();
  }

  function sync(w: World) {
    world = w;
    if (!on) return;
    // Fixed rule 3: a step of the turn may have made the chat held, so what the server said before it no longer counts.
    const step = w.turn ? `${w.turn.active} ${w.turn.steps}` : "";
    if (step !== mark) {
      mark = step;
      clear = false;
      unsure = false;
      if (asking || (session && !session.local && !w.held)) askHeld();
    }
    closeIfHeld();
    // The turn.
    const t = w.turn;
    const another = turnOn && t !== undefined && ((turnKey !== "" && t.key !== "" && t.key !== turnKey) || t.text.length < Math.min(spokenTo, turnText.length));
    if (t?.active && (!turnOn || another)) {
      turnOn = true;
      turnKey = t.key;
      turnText = t.text;
      turnBegan(true);
    } else if (turnOn) {
      if (t) {
        turnText = t.text;
        if (t.key) turnKey = t.key;
        if (!t.active) {
          turnOn = false;
          turnFailed = t.failed;
        }
      } else {
        turnOn = false; // the screen has put the turn away: what was read of it is all there is
      }
    }
    // The cards: while one waits it does not listen, and nothing here answers it.
    if (w.cards > 0 && !cardsHold) {
      cardsHold = true;
      cardsSaid = false;
      if (view.phase === "listening") pause("cards", words.cards, false);
      else closeSession(false);
    } else if (w.cards === 0 && cardsHold) {
      cardsHold = false;
      if (why === "cards") {
        why = "";
        if (turnOn) show({ phase: "replying", started: false, interim: "", message: voice() ? words.replying : words.replyingUnspoken, problem: false });
        else if (wantListen) listen();
        else {
          why = "you";
          show({ phase: "paused", message: words.paused, problem: false });
        }
      }
    }
    if (why === "held" && view.phase === "paused" && wantListen && !cardsHold && (mayListen() || mustAsk())) listen();
    if (sendWaiting && view.phase === "listening" && !w.busy && !cardsHold) sendNow();
    pump();
  }

  function reset() {
    for (const name of Object.keys(timers) as (keyof typeof timers)[]) cancel(name);
    forget();
    listenNext = false;
    utterances++;
    utter = null;
    closeSession(false);
    wantListen = false;
    heard = false;
    sendWaiting = false;
    awaiting = false;
    turnOn = false;
    turnKey = "";
    turnText = "";
    turnFailed = false;
    spokenTo = 0;
    skip = false;
    voiceBroke = false;
    cardsHold = false;
    cardsSaid = false;
    why = "";
    said = [];
    quickEnds = 0;
  }

  return {
    view: () => view,
    enter() {
      if (on) return;
      if (!view.available) {
        show({ message: view.reason, problem: true });
        return;
      }
      reset();
      mark = world.turn ? `${world.turn.active} ${world.turn.steps}` : "";
      on = true;
      wantListen = true;
      halfDuplex = false;
      o.speaker?.prime();
      cardsHold = world.cards > 0;
      const t = world.turn;
      if (t?.active) {
        // A reply is under way: what has arrived was read on the screen, and the rest is spoken.
        turnOn = true;
        turnKey = t.key;
        turnText = t.text;
        turnBegan(false);
        pump();
        return;
      }
      listen();
    },
    leave() {
      if (!on) {
        if (view.message) show({ message: "", problem: false });
        return;
      }
      reset();
      o.speaker?.cancel();
      on = false;
      show({ phase: "off", started: false, interim: "", message: "", problem: false });
    },
    tap() {
      if (!on) return;
      if (view.phase === "listening") pause("you", words.paused, false);
      else if (view.phase === "paused") {
        wantListen = true;
        o.speaker?.prime(); // a press: the browser lets the page speak from here
        forget(); // and asks again whether the chat is held
        listen();
      } else interrupt();
    },
    interrupt,
    sync,
    typed() {
      if (!on || view.phase !== "listening") return;
      if (session) session.pending = ""; // the person has taken over: what was still being heard is left out
      pause("typed", words.typed, false);
    },
    dispose() {
      if (!on) return;
      reset();
      o.speaker?.cancel();
      on = false;
    },
  };
}
