// Voice mode on the screen (P10-02): the composer's voice mode button, the
// panel over the box that says what voice mode is doing, and the hook that
// joins the browser's speech recognition and its voice to the machine in
// voiceMode.ts.
//
// The provider is the browser (decision 1065). It hears with its own
// recognizer, asked to work on the device where it can, and speaks with a
// voice on the device. Keystone receives no audio; all voice mode asks of it
// is whether the chat is held (heldSpeech.ts, fixed rule 3). A spoken
// message goes through the composer's own send action as an ordinary turn,
// so its model calls and tool calls are recorded as any other's.
// This file names no way to send, to reach the network or to answer an
// approval card; the voice mode check in tools/verify reads it for that.
//
// One voice mode serves the page, kept here outside the composers, as
// turns.ts keeps the replies: the new chat's first message moves the person
// to the chat's own address, where another composer is drawn, and voice
// mode goes on. Going to any other place leaves it.
//
// There is no mockup of the button or the panel, so they are built from the
// tokens beside dictation's, and are provisional.

import { useEffect, useRef, useState, useSyncExternalStore, type RefObject } from "react";
import { useMatch } from "react-router";
import { listSettings } from "./api";
import { useApprovals } from "./Approval";
import { askHeld, askOnDevice, inProject, stepsOf } from "./heldSpeech";
import { Icon } from "./Icon";
import { usePickEntry } from "./modelPicks";
import { isActive, useLive } from "./turns";
import { createVoiceMode, readVoiceModeSettings, replyText, words, type Recognizer, type Speaker, type VoiceMode, type VoiceModeSettings, type VoiceView, type World } from "./voiceMode";
import "./voice-mode.css";

/** What a composer holds of voice mode. */
export type VoiceControl = {
  /** voice.mode is on, the settings were read and this composer is one voice mode is offered in: draw the button. */
  shown: boolean;
  /** Voice mode is on. */
  on: boolean;
  view?: VoiceView;
  /** The voice mode button: start it, or leave it. */
  toggle: () => void;
  /** The round control: pause or start listening, or interrupt the reply. */
  tap: () => void;
  leave: () => void;
};

/** What the machine may do to the composer on the screen: put heard words in its box, and ask it to send. */
type Hands = { write: (words: string) => void; send: () => void };

type LocalRecognizer = Recognizer & { processLocally?: boolean };
type Made = new () => LocalRecognizer;
type Speech = { SpeechRecognition?: Made; webkitSpeechRecognition?: Made };

function recognizerClass(): Made | undefined {
  const w = window as unknown as Speech;
  return w.SpeechRecognition ?? w.webkitSpeechRecognition;
}

/** The browser's recognizer, asked to work on the device when local is true; null when the browser has none. */
function browserRecognizer(): ((local: boolean) => Recognizer) | null {
  const Made = recognizerClass();
  if (!Made) return null;
  return (local) => {
    const r = new Made();
    if (local) r.processLocally = true;
    return r;
  };
}

/** The browser's voice, or null when it has none. Only a voice on the device is ever spoken with. */
function browserSpeaker(): Speaker | null {
  const synth = window.speechSynthesis;
  if (!synth || typeof SpeechSynthesisUtterance === "undefined") return null;
  // What is being said is kept until it ends: some browsers drop an utterance nothing holds.
  const held = new Set<SpeechSynthesisUtterance>();
  synth.getVoices(); // some browsers read their voices only once they are asked
  return {
    voices: () => synth.getVoices().map((v) => ({ name: v.name, lang: v.lang, local: v.localService, default: v.default })),
    prime: () => {
      try {
        synth.cancel();
        const quiet = new SpeechSynthesisUtterance(" ");
        quiet.volume = 0;
        synth.speak(quiet);
      } catch {
        // the reply will say that the voice did not start
      }
    },
    speak: (text, how, on) => {
      const voice = synth.getVoices().find((v) => v.name === how.voice && v.localService);
      if (!voice) {
        on.error("voice-unavailable");
        return;
      }
      const u = new SpeechSynthesisUtterance(text);
      u.voice = voice;
      u.lang = how.lang;
      u.rate = how.rate;
      u.onstart = () => on.start();
      u.onend = () => {
        held.delete(u);
        on.end();
      };
      u.onerror = (e) => {
        held.delete(u);
        on.error(e.error || "failed");
      };
      held.add(u);
      synth.speak(u);
    },
    cancel: () => {
      held.clear();
      synth.cancel();
    },
  };
}

// The page's one voice mode.
let machine: VoiceMode | undefined;
let madeWith = "";
let view: VoiceView | undefined;
let hands: Hands | undefined;
/** The composer voice mode is in: "new", a chat's id, or the project the chat will be made in (inProject). */
let place = "";
const unmade = (key: string) => key === "new" || key.startsWith(inProject(""));
let world: World = { busy: false, cards: 0, held: false };
/** The browser recognizes speech on the device, in the language asked for. */
let onDevice = false;
const listeners = new Set<() => void>();

function subscribe(fn: () => void): () => void {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

// A page put away stops listening; a reply goes on being spoken.
let watching = false;
function watchPage() {
  if (watching) return;
  watching = true;
  document.addEventListener("visibilitychange", () => {
    if (document.hidden && machine?.view().phase === "listening") machine.tap();
  });
}

/** Makes the page's voice mode for these settings, unless it is on: a change on Settings is used the next time it starts. */
function ensure(settings: VoiceModeSettings) {
  const key = JSON.stringify(settings);
  if (machine && (machine.view().on || key === madeWith)) return;
  machine?.dispose();
  madeWith = key;
  machine = createVoiceMode({
    make: browserRecognizer(),
    local: () => onDevice,
    ask: (answer) => askHeld(place === "new" ? undefined : place, answer),
    speaker: browserSpeaker(),
    secure: window.isSecureContext,
    settings,
    browserLanguage: navigator.language ?? "",
    write: (heard) => hands?.write(heard),
    send: () => hands?.send(),
    changed: (v) => {
      view = v;
      for (const l of listeners) l();
    },
    clock: {
      after: (ms, fn) => {
        const id = window.setTimeout(fn, ms);
        return () => window.clearTimeout(id);
      },
      now: () => Date.now(),
    },
  });
  view = machine.view();
  machine.sync(world);
  askOnDevice(settings.language || (navigator.language ?? ""), (can) => {
    onDevice = can;
    machine?.sync(world); // a held chat may now be listened to
  });
  watchPage();
  for (const l of listeners) l();
}

/** A composer came to the screen. Voice mode goes with the new chat's first message to its chat, and nowhere else. */
function attach(key: string, h: Hands) {
  hands = h;
  if (machine?.view().on && place !== key && !(unmade(place) && !unmade(key))) machine.leave();
  place = key;
}

/** A composer left the screen. When no other takes its place, voice mode is left. */
function detach(h: Hands) {
  if (hands !== h) return;
  hands = undefined;
  window.setTimeout(() => {
    if (!hands) machine?.leave();
  }, 400);
}

/**
 * Voice mode for one composer: area is its box, text and setText its text,
 * and composer its state and its own send action. Voice mode writes to the
 * box only through setText, and sends only by asking the composer to.
 * Offered on the new chat, on a project's page and in a chat.
 */
export function useVoiceMode(
  area: RefObject<HTMLTextAreaElement | null>,
  text: string,
  setText: (text: string) => void,
  composer: {
    /** The composer cannot send now. */
    busy: boolean;
    /** The composer's send action: what Enter and the send button do. */
    send: () => void;
    /** Stops dictation: the two never listen at once. */
    quiet: () => void;
  },
): VoiceControl {
  const chat = useMatch("/chats/:id")?.params.id;
  const home = useMatch("/") !== null;
  const project = useMatch("/projects/:id")?.params.id; // a chat begun in a project (P9-01)
  const offered = home || chat !== undefined || project !== undefined;
  const key = chat ?? (project ? inProject(project) : "new");
  const [settings, setSettings] = useState<VoiceModeSettings>();
  const v = useSyncExternalStore(subscribe, () => view);
  const live = useLive(chat);
  const cards = useApprovals(chat ?? "").filter((a) => a.status === "pending").length;
  // The model route's newest answer says whether the chat holds sensitive content (fixed rule 3).
  const held = usePickEntry(chat ?? "")?.choice?.held === true;
  const busy = composer.busy;

  const now = useRef(text); // the box's text, as drawn or as voice mode just wrote it
  const drawn = useRef(text); // the box's text as the screen last drew it
  const written = useRef(text); // the box's text as voice mode, or the last render, left it
  const wantSend = useRef(false); // send once the screen holds the words
  const sendNow = useRef(composer.send);
  now.current = text;
  drawn.current = text;
  sendNow.current = composer.send;

  // The settings, read through the settings route each time a composer opens.
  useEffect(() => {
    if (!offered) return;
    let live = true;
    listSettings().then(
      (r) => live && setSettings(readVoiceModeSettings(r.settings)),
      () => {}, // no settings, no voice mode
    );
    return () => {
      live = false;
    };
  }, [offered]);

  const wanted = offered && settings?.mode === true;
  useEffect(() => {
    if (wanted && settings) ensure(settings);
  }, [wanted, settings]);

  // This composer is the one voice mode writes to and sends through.
  useEffect(() => {
    if (!offered) return;
    const mine: Hands = {
      write: (heard) => {
        const before = now.current;
        const next = before.trim() === "" ? heard : before + (/\s$/.test(before) ? "" : " ") + heard;
        now.current = next;
        written.current = next;
        setText(next);
      },
      send: () => {
        if (now.current === drawn.current) sendNow.current();
        else wantSend.current = true; // the screen does not hold the last words yet
      },
    };
    attach(key, mine);
    return () => detach(mine);
  }, [offered, key, setText]);

  // Once the screen holds the words, the composer's own send sends them.
  useEffect(() => {
    if (!wantSend.current || text !== written.current) return;
    wantSend.current = false;
    composer.send();
  });

  // The chat, as the machine is told of it: its turn and the reply's words so far, its cards, whether it is held.
  const turnKey = live?.turnId ?? "";
  const turnText = live ? replyText(live.written, live.draft) : "";
  const turnActive = isActive(live);
  const turnSteps = stepsOf(live);
  const turnFailed = live?.state === "failed";
  const hasTurn = live !== undefined;
  const ready = v !== undefined;
  useEffect(() => {
    if (!offered) return;
    world = { busy, cards, held, turn: hasTurn ? { key: turnKey, text: turnText, steps: turnSteps, active: turnActive, failed: turnFailed } : undefined };
    machine?.sync(world);
  }, [offered, ready, busy, cards, held, hasTurn, turnKey, turnText, turnSteps, turnActive, turnFailed]);

  // A change of the text that voice mode did not make is the person's: it
  // stops listening for them to finish by hand. An emptied box is a message
  // that was sent, not typing.
  useEffect(() => {
    if (text === written.current) return;
    written.current = text;
    if (offered && text !== "") machine?.typed();
  }, [text, offered]);

  return {
    shown: wanted && v !== undefined,
    on: wanted && v?.on === true,
    view: v,
    toggle: () => {
      const m = machine;
      if (!m) return;
      if (m.view().on || m.view().message) {
        m.leave(); // leave it, or put the reason it cannot start away
        return;
      }
      composer.quiet();
      area.current?.blur(); // a phone's keyboard goes down: the conversation has the screen
      m.enter();
    },
    tap: () => machine?.tap(),
    leave: () => machine?.leave(),
  };
}

/** The voice mode button, after the microphone. Dimmed with its reason, and still focusable, when the browser cannot listen. */
export function VoiceButton({ voice }: { voice: VoiceControl }) {
  const v = voice.view;
  if (!voice.shown || !v) return null;
  const label = !v.available ? words.unavailableLabel : v.on ? words.leaveLabel : words.enterLabel;
  const title = !v.available ? v.reason : v.on ? words.leaveLabel : `${words.enterLabel}. ${words.where}`;
  return (
    <button
      type="button"
      className={"icon-button voice-button" + (v.on ? " is-on" : "") + (v.available ? "" : " is-unavailable")}
      aria-label={label}
      title={title}
      aria-pressed={v.on}
      aria-disabled={!v.available || undefined}
      onClick={voice.toggle}
    >
      <Icon name="voice" size={18} />
    </button>
  );
}

/**
 * The panel over the box while voice mode is on: a dot and what it is
 * doing, the words still being heard, the round control and the way out.
 * Off, it is only the sentence that says why voice mode cannot start.
 */
export function VoicePanel({ voice }: { voice: VoiceControl }) {
  const v = voice.view;
  if (!voice.shown || !v) return null;
  if (!v.on) {
    return (
      <div className={v.message ? "voice-panel is-off" : "offscreen"}>
        <p className={v.problem ? "voice-message is-problem" : "voice-message"} role="status">
          {v.message}
        </p>
      </div>
    );
  }
  const label = v.action === "pause" ? words.pauseLabel : v.action === "interrupt" ? words.interruptLabel : words.resumeLabel;
  const live = (v.phase === "listening" && v.started) || v.phase === "speaking";
  return (
    <div
      className={`voice-panel is-on is-${v.phase}`}
      role="group"
      aria-label="Voice mode"
      onKeyDown={(e) => {
        if (e.key !== "Escape") return;
        e.preventDefault(); // Escape leaves voice mode
        voice.leave();
      }}
    >
      <button type="button" className={`voice-main is-${v.action}`} aria-label={label} title={label} onClick={voice.tap}>
        {/* Always the microphone: the composer's own square stops the turn, and this never does. */}
        <Icon name="mic" size={24} />
      </button>
      <div className="voice-status">
        <p className={v.problem ? "voice-message is-problem" : "voice-message"} role="status">
          <span className={"voice-dot" + (live ? " is-live" : "")} aria-hidden="true" />
          {v.message}
        </p>
        {v.interim && <p className="voice-interim">{v.interim}</p>}
      </div>
      <button type="button" className="voice-leave" aria-label={words.leaveLabel} title={words.leaveLabel} onClick={voice.leave}>
        <Icon name="close" size={20} />
      </button>
    </div>
  );
}
