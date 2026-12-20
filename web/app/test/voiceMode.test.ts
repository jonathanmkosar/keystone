// The proof of P10-02: a spoken turn round-trips. What is heard is shown in
// the box, the composer's own send sends it, the reply is spoken as it
// arrives, and voice mode listens again. Run by Node's own test runner
// (`npm test` in web/app, and the `voicemode` check in tools/verify), with a
// fake recognizer, a fake voice and a fake clock in place of the browser's
// (decision 0501). No microphone and no model is used.

import assert from "node:assert/strict";
import { test } from "node:test";
import {
  codeWords,
  createVoiceMode,
  durationMs,
  errorWords,
  isEcho,
  nextChunk,
  onlyStops,
  pickVoice,
  readVoiceModeSettings,
  replyText,
  speakable,
  words,
  type Recognizer,
  type ResultEvent,
  type Speaker,
  type Voice,
  type VoiceModeSettings,
  type VoiceView,
  type World,
} from "../src/voiceMode.ts";

/** A recognizer that does what the test says, and remembers what it was asked. */
class FakeRecognizer implements Recognizer {
  lang = "";
  continuous = false;
  interimResults = false;
  maxAlternatives = 0;
  onstart: (() => void) | null = null;
  onresult: ((e: ResultEvent) => void) | null = null;
  onerror: ((e: { error: string }) => void) | null = null;
  onend: (() => void) | null = null;
  calls: string[] = [];
  results: { isFinal: boolean; text: string }[] = [];
  /** The browser was asked to recognize on the device. */
  local: boolean;
  constructor(local: boolean) {
    this.local = local;
  }
  /** Still open: started, and neither aborted nor stopped. */
  get open() {
    return this.calls.includes("start") && !this.calls.includes("abort") && !this.calls.includes("stop");
  }
  start() {
    this.calls.push("start");
  }
  stop() {
    this.calls.push("stop");
  }
  abort() {
    this.calls.push("abort");
  }
  began() {
    this.onstart?.();
  }
  /** Sets result i of the session and sends the whole list, as the browser does. */
  hear(i: number, text: string, isFinal: boolean) {
    this.results[i] = { isFinal, text };
    const list = this.results.map((r) => Object.assign([{ transcript: r.text }], { isFinal: r.isFinal }));
    this.onresult?.({ resultIndex: i, results: list });
  }
  fail(error: string) {
    this.onerror?.({ error });
  }
  ended() {
    this.onend?.();
  }
}

/** A voice that says nothing, and remembers what it was asked to say. */
class FakeSpeaker implements Speaker {
  list: Voice[] = [
    { name: "Cloud Aria", lang: "en-GB", local: false, default: true },
    { name: "Harbour", lang: "en-GB", local: true, default: false },
    { name: "Quay", lang: "fr-FR", local: true, default: false },
  ];
  primed = 0;
  cancels = 0;
  spoken: { text: string; voice: string; rate: number }[] = [];
  now: { start(): void; end(): void; error(code: string): void } | null = null;
  voices() {
    return this.list;
  }
  prime() {
    this.primed++;
  }
  speak(text: string, how: { voice: string; lang: string; rate: number }, on: { start(): void; end(): void; error(code: string): void }) {
    this.spoken.push({ text, voice: how.voice, rate: how.rate });
    this.now = on;
  }
  cancel() {
    this.cancels++;
    this.now = null;
  }
  /** The voice starts and finishes the piece it was last given. */
  finish() {
    const on = this.now;
    assert.ok(on, "nothing is being spoken");
    this.now = null;
    on.start();
    on.end();
  }
  get said() {
    return this.spoken.map((s) => s.text);
  }
}

/** A clock whose time moves only when the test says. */
class FakeClock {
  time = 0;
  timers: { at: number; fn: () => void; live: boolean }[] = [];
  now() {
    return this.time;
  }
  after(ms: number, fn: () => void) {
    const t = { at: this.time + ms, fn, live: true };
    this.timers.push(t);
    return () => {
      t.live = false;
    };
  }
  pass(ms: number) {
    this.time += ms;
    for (const t of [...this.timers]) {
      if (t.live && t.at <= this.time) {
        t.live = false;
        t.fn();
      }
    }
  }
}

const settings: VoiceModeSettings = { mode: true, language: "", interim: true, pauseMs: 1_800, interrupt: true, idleMs: 120_000, onDevice: true, voice: "", rate: 1, startWaitMs: 4_000 };

/**
 * The chat screen as it is, without React: the box, the composer's send
 * action (the only thing that sends), the turn the send starts, and the
 * world the screen tells the machine about. Voice mode is given only
 * `write`, `send` and `changed`.
 */
function chat(opts: { settings?: Partial<VoiceModeSettings>; make?: "none"; secure?: boolean; local?: boolean; speaker?: "none"; held?: boolean; text?: string; deaf?: boolean; ask?: "later" } = {}) {
  const recs: FakeRecognizer[] = [];
  const speaker = new FakeSpeaker();
  const clock = new FakeClock();
  const box = { text: opts.text ?? "", sent: [] as string[], answered: 0, views: [] as VoiceView[] };
  let world: World = { busy: false, cards: 0, held: opts.held ?? false };
  /** The questions put to the server, whether the chat is held. It answers at once, unless the test answers for it. */
  const asked: ((held: boolean | undefined) => void)[] = [];
  const v = createVoiceMode({
    make:
      opts.make === "none"
        ? null
        : (local) => {
            const r = new FakeRecognizer(local);
            recs.push(r);
            return r;
          },
    local: () => opts.local ?? false,
    ask: (answer) => {
      asked.push(answer);
      if (opts.ask !== "later") answer(world.held);
    },
    speaker: opts.speaker === "none" ? null : speaker,
    secure: opts.secure ?? true,
    settings: { ...settings, ...opts.settings },
    browserLanguage: "en-GB",
    write: (w) => {
      box.text = box.text.trim() === "" ? w : `${box.text} ${w}`;
    },
    send: () => send(),
    changed: (view) => box.views.push(view),
    clock,
  });
  const tell = (patch: Partial<World>) => {
    world = { ...world, ...patch };
    v.sync(world);
  };
  /** Composer.tsx's send(): nothing while a reply arrives or the box is empty; otherwise the box goes as a message and a turn begins. */
  function send() {
    if (opts.deaf || world.busy || box.text.trim() === "") return;
    box.sent.push(box.text.trim());
    box.text = "";
    tell({ busy: true, turn: { key: "", text: "", steps: 0, active: true, failed: false } });
  }
  /** The reply so far. */
  const reply = (text: string, key = "t1", steps = 1) => tell({ busy: true, turn: { key, text, steps, active: true, failed: false } });
  /** The turn ends with this reply, and the composer can send again. */
  const end = (text: string, key = "t1", failed = false) => tell({ busy: false, turn: { key, text, steps: 1, active: false, failed } });
  v.sync(world);
  return { v, recs, speaker, clock, box, asked, tell, send, reply, end, rec: () => recs[recs.length - 1] };
}

test("a spoken turn round-trips: heard, shown, sent by the composer, spoken as it arrives, and listening again", () => {
  const c = chat();
  c.v.enter();
  assert.equal(c.v.view().on, true);
  assert.equal(c.v.view().phase, "listening");
  assert.equal(c.v.view().message, words.waiting);
  assert.equal(c.speaker.primed, 1, "the voice is woken inside the press that starts voice mode");
  c.rec().began();
  assert.equal(c.v.view().message, words.listening);
  c.rec().hear(0, "when does the", false);
  assert.equal(c.v.view().interim, "when does the", "the words still being heard are shown");
  assert.equal(c.box.text, "");
  c.rec().hear(0, "when does the ferry leave", true);
  assert.equal(c.box.text, "when does the ferry leave", "what was heard is in the box for the person to see");
  assert.deepEqual(c.box.sent, [], "nothing is sent until the pause");
  c.clock.pass(1_799);
  assert.deepEqual(c.box.sent, []);
  c.clock.pass(1);
  assert.deepEqual(c.box.sent, ["when does the ferry leave"], "the composer's send sent the box after the pause");
  assert.equal(c.v.view().phase, "replying");
  assert.equal(c.rec().open, false, "it does not listen while it waits for the reply");

  // The reply arrives in pieces: a whole sentence is spoken as soon as it is whole.
  c.reply("The ferry leaves");
  assert.deepEqual(c.speaker.said, []);
  c.reply("The ferry leaves at nine. It takes for");
  assert.deepEqual(c.speaker.said, ["The ferry leaves at nine."]);
  assert.equal(c.v.view().phase, "speaking");
  assert.equal(c.speaker.spoken[0].voice, "Harbour", "a voice on the device, never the cloud's");
  c.reply("The ferry leaves at nine. It takes forty minutes. Bring a coat");
  assert.equal(c.speaker.said.length, 1, "one piece is spoken at a time");
  c.speaker.finish();
  assert.deepEqual(c.speaker.said, ["The ferry leaves at nine.", "It takes forty minutes."]);
  c.end("The ferry leaves at nine. It takes forty minutes. Bring a coat");
  c.speaker.finish();
  assert.deepEqual(c.speaker.said, ["The ferry leaves at nine.", "It takes forty minutes.", "Bring a coat"], "what was left is said once the turn has ended");
  assert.equal(c.v.view().phase, "speaking");
  c.speaker.finish();
  assert.equal(c.v.view().phase, "listening", "the reply was spoken: it listens for the next message");
  assert.equal(c.rec().open, true);

  // And a second turn.
  c.rec().hear(0, "and the last one back", true);
  c.clock.pass(1_800);
  assert.deepEqual(c.box.sent, ["when does the ferry leave", "and the last one back"]);
  c.end("At six.", "t2");
  assert.deepEqual(c.speaker.said.slice(3), ["At six."]);
});

test("a pause is no new word, final or not: words never made final are sent as they stand", () => {
  const c = chat();
  c.v.enter();
  c.rec().hear(0, "book the", false);
  c.clock.pass(1_000);
  c.rec().hear(0, "book the early boat", false);
  c.clock.pass(1_000);
  assert.deepEqual(c.box.sent, [], "a new word starts the pause again");
  c.clock.pass(800);
  assert.deepEqual(c.box.sent, ["book the early boat"]);
});

test("words already in the box go with the spoken ones", () => {
  const c = chat({ text: "About Sunday:" });
  c.v.enter();
  c.rec().hear(0, "is the market open", true);
  assert.equal(c.box.text, "About Sunday: is the market open");
  c.clock.pass(1_800);
  assert.deepEqual(c.box.sent, ["About Sunday: is the market open"]);
});

test("the control interrupts a reply: the voice stops, the turn goes on, and the next message waits for it to end", () => {
  const c = chat({ settings: { interrupt: false } });
  c.v.enter();
  c.rec().hear(0, "tell me about the lighthouse", true);
  c.clock.pass(1_800);
  c.reply("It was built in 1890. It has two hundred steps. ");
  assert.equal(c.v.view().phase, "speaking");
  assert.equal(c.v.view().action, "interrupt");
  assert.equal(c.v.view().message, words.speaking);
  const before = c.speaker.cancels;
  c.v.tap();
  assert.equal(c.speaker.cancels, before + 1, "the voice is stopped at once");
  assert.equal(c.v.view().phase, "listening");
  c.reply("It was built in 1890. It has two hundred steps. The lamp is electric now. ");
  assert.equal(c.speaker.said.length, 1, "the rest of an interrupted reply is not spoken");
  c.rec().hear(0, "who keeps it", true);
  c.clock.pass(1_800);
  assert.deepEqual(c.box.sent, ["tell me about the lighthouse"], "the turn is still under way: nothing is sent over it");
  assert.equal(c.v.view().message, words.heardWaiting);
  c.end("It was built in 1890. It has two hundred steps. The lamp is electric now. ");
  assert.deepEqual(c.box.sent, ["tell me about the lighthouse", "who keeps it"], "sent when the reply ended");
  c.end("A keeper from the village.", "t2");
  assert.equal(c.speaker.said.at(-1), "A keeper from the village.", "the next reply is spoken");
});

test("speaking over a reply interrupts it, and what was said is the next message", () => {
  const c = chat();
  c.v.enter();
  c.rec().hear(0, "what is the tide doing", true);
  c.clock.pass(1_800);
  c.reply("The tide is going out until four this afternoon. ");
  assert.equal(c.v.view().message, words.speakingOpen);
  const ear = c.rec();
  assert.equal(ear.open, true, "it listens for an interruption while it speaks");
  ear.hear(0, "and tomorrow morning", false);
  assert.equal(c.v.view().phase, "listening", "the person spoke: the voice stopped");
  assert.equal(c.speaker.now, null);
  ear.hear(0, "and tomorrow morning", true);
  assert.equal(c.box.text, "and tomorrow morning");
  c.end("The tide is going out until four this afternoon. ");
  c.clock.pass(1_800);
  assert.deepEqual(c.box.sent, ["what is the tide doing", "and tomorrow morning"]);
});

test("the reply's own echo is not an interruption, and is never a message", () => {
  const c = chat();
  c.v.enter();
  c.rec().hear(0, "what is the tide doing", true);
  c.clock.pass(1_800);
  c.reply("The tide is going out until four this afternoon. ");
  const ear = c.rec();
  ear.hear(0, "the tide is going out", false);
  ear.hear(0, "the tide is going out until four", true);
  assert.equal(c.v.view().phase, "speaking", "the microphone heard the voice, not the person");
  assert.equal(c.box.text, "");
  ear.hear(1, "um", false);
  assert.equal(c.v.view().phase, "speaking", "one stray word is not an interruption");
  c.end("The tide is going out until four this afternoon. ");
  c.speaker.finish();
  assert.equal(c.v.view().phase, "listening");
  assert.equal(c.box.text, "", "nothing of the echo reached the box");
  c.clock.pass(10_000);
  assert.deepEqual(c.box.sent, ["what is the tide doing"]);
});

test("“stop” stops the voice and is not sent as a message", () => {
  const c = chat();
  c.v.enter();
  c.rec().hear(0, "read me the forecast", true);
  c.clock.pass(1_800);
  c.reply("Rain until noon, then bright spells in the west. ");
  const ear = c.rec();
  ear.hear(0, "stop", true);
  assert.equal(c.v.view().phase, "listening");
  assert.equal(c.box.text, "", "the word that stopped the voice is no message");
  c.end("Rain until noon, then bright spells in the west. ");
  c.clock.pass(5_000);
  assert.deepEqual(c.box.sent, ["read me the forecast"]);
});

test("with voice.mode_interrupt off it does not listen while it speaks", () => {
  const c = chat({ settings: { interrupt: false } });
  c.v.enter();
  c.rec().hear(0, "read me the forecast", true);
  c.clock.pass(1_800);
  const before = c.recs.length;
  c.reply("Rain until noon, then bright spells. ");
  assert.equal(c.recs.length, before, "no recognizer is opened beside the voice");
});

test("an approval card is never answered by voice: while one waits it does not listen, and says where the answer is", () => {
  const c = chat();
  c.v.enter();
  c.rec().hear(0, "send the note to the harbour office", true);
  c.clock.pass(1_800);
  c.reply("I will send it now. ");
  c.tell({ cards: 1 });
  assert.equal(c.rec().open, false, "the recognizer closes when a card waits");
  c.speaker.finish();
  assert.deepEqual(c.speaker.said, ["I will send it now.", words.cardsAloud], "it says aloud, once, that the answer is on the screen");
  c.speaker.finish();
  assert.equal(c.v.view().phase, "paused");
  assert.equal(c.v.view().message, words.cards);
  const opened = c.recs.length;
  c.v.tap(); // the person presses the microphone: it still does not listen
  assert.equal(c.recs.length, opened, "no recognizer is opened while a card waits");
  assert.equal(c.v.view().message, words.cards);
  assert.equal(c.box.answered, 0, "voice mode is given no way to answer a card");
  // The person answers on the card: the turn goes on and its reply is spoken.
  c.tell({ cards: 0 });
  assert.equal(c.v.view().phase, "replying");
  c.end("I will send it now. It is sent.");
  assert.equal(c.speaker.said.at(-1), "It is sent.");
  c.speaker.finish();
  assert.equal(c.v.view().phase, "listening");
});

test("a card that comes while it listens stops the listening and keeps the words in the box, unsent", () => {
  const c = chat();
  c.v.enter();
  c.rec().hear(0, "yes go ahead", true);
  c.tell({ busy: true, cards: 1 });
  assert.equal(c.v.view().phase, "paused");
  c.clock.pass(10_000);
  assert.deepEqual(c.box.sent, [], "what was heard beside a card is not sent");
  assert.equal(c.box.text, "yes go ahead");
});

test("fixed rule 3: in a held chat it listens only when the browser recognizes on the device", () => {
  const cloud = chat({ held: true, local: false });
  cloud.v.enter();
  assert.equal(cloud.recs.length, 0, "no recognizer is ever opened");
  assert.equal(cloud.v.view().phase, "paused");
  assert.equal(cloud.v.view().message, words.held);
  cloud.v.tap();
  assert.equal(cloud.recs.length, 0);

  const device = chat({ held: true, local: true, settings: { onDevice: false } });
  device.v.enter();
  assert.equal(device.v.view().phase, "listening");
  assert.equal(device.rec().local, true, "asked to recognize on the device, whatever voice.mode_on_device says");
});

test("fixed rule 3: a chat that becomes held stops being listened to, and its reply is still spoken by the device's voice", () => {
  const c = chat({ local: false });
  c.v.enter();
  assert.equal(c.rec().local, false);
  c.rec().hear(0, "what did the letter", false);
  c.tell({ held: true });
  assert.equal(c.rec().open, false);
  assert.equal(c.v.view().phase, "paused");
  assert.equal(c.v.view().message, words.held);
  assert.equal(c.box.text, "", "words not yet in the box are dropped");
  // A typed message's reply is still spoken: the voice is on the device.
  c.box.text = "what did the letter say";
  c.send();
  c.end("It asked for the keys back.");
  assert.deepEqual(c.speaker.spoken.map((s) => s.voice), ["Harbour"]);
  c.speaker.finish();
  assert.equal(c.v.view().phase, "paused", "and it does not listen afterwards");
  assert.equal(c.recs.filter((r) => r.open).length, 0);
  // Not held any more (another chat's answer): it listens again by itself.
  c.tell({ held: false });
  assert.equal(c.v.view().phase, "listening");
});

test("fixed rule 3: it does not listen until the server has said the chat is not held, and one it cannot tell of counts as held", () => {
  const c = chat({ ask: "later" });
  c.v.enter();
  assert.equal(c.recs.length, 0, "nothing is opened while it is asked");
  assert.equal(c.v.view().message, words.waiting);
  c.asked[0](false);
  assert.equal(c.rec().open, true);
  c.v.leave();

  const held = chat({ ask: "later" });
  held.v.enter();
  held.asked[0](true);
  assert.equal(held.recs.length, 0);
  assert.equal(held.v.view().message, words.held);

  const lost = chat({ ask: "later" });
  lost.v.enter();
  lost.asked[0](undefined);
  assert.equal(lost.recs.length, 0);
  assert.equal(lost.v.view().phase, "paused");
  assert.equal(lost.v.view().message, words.unsure);
  lost.v.tap(); // it asks again
  lost.asked[1](false);
  assert.equal(lost.rec().open, true);

  const slow = chat({ ask: "later" });
  slow.v.enter();
  slow.clock.pass(4_000);
  assert.equal(slow.v.view().message, words.unsure, "an answer that does not come is no answer");
  slow.asked[0](false);
  assert.equal(slow.recs.length, 0, "and one that comes too late is not used");
});

test("fixed rule 3: left or paused while it is asked, it does not listen when the answer comes", () => {
  for (const stop of ["leave", "tap"] as const) {
    const c = chat({ ask: "later" });
    c.v.enter();
    c.v[stop]();
    c.asked[0](false);
    assert.equal(c.recs.length, 0, stop);
  }
});

test("fixed rule 3: a reply is not spoken beside the browser maker's recognizer until the server, asked since its last step, says the chat is not held", () => {
  const c = chat({ ask: "later" });
  c.v.enter();
  c.asked[0](false);
  c.rec().hear(0, "what did the letter say", true);
  c.clock.pass(1_800);
  c.reply("It asked for the keys back. ", "t1", 2); // a tool read a page, and the reply began
  assert.equal(c.asked.length, 2);
  assert.deepEqual(c.speaker.said, [], "the voice waits for the answer");
  assert.equal(c.recs.length, 1);
  c.asked[1](true); // the page was in a sensitive space: the screen has not been told yet
  assert.deepEqual(c.speaker.said, ["It asked for the keys back."], "it is spoken by the device's voice");
  assert.equal(c.recs.length, 1, "and nothing listens to it");
  c.speaker.finish();
  c.end("It asked for the keys back. ");
  assert.equal(c.v.view().message, words.held);
  assert.equal(c.recs.length, 1);
});

test("fixed rule 3: a later step of the reply is asked about again, and a chat found held stops being listened to", () => {
  const c = chat({ ask: "later" });
  c.v.enter();
  c.asked[0](false);
  c.rec().hear(0, "look it up", true);
  c.clock.pass(1_800);
  c.reply("Looking now. ", "t1", 1);
  c.asked[1](false);
  const barge = c.rec();
  assert.equal(barge.open, true, "it listens for an interruption");
  c.reply("Looking now. ", "t1", 3); // a tool ran
  assert.equal(c.asked.length, 3);
  c.asked[2](true);
  assert.equal(barge.open, false);
  barge.hear(0, "read me the private part", true);
  assert.equal(c.box.text, "", "what a closed recognizer says is not used");
  assert.equal(c.v.view().phase, "speaking", "the voice goes on");
  // An older answer does not undo a newer one.
  const d = chat({ ask: "later" });
  d.v.enter();
  d.asked[0](false);
  d.tell({ turn: { key: "t9", text: "", steps: 1, active: true, failed: false } });
  d.v.interrupt();
  d.tell({ turn: { key: "t9", text: "", steps: 2, active: true, failed: false } });
  d.asked[1](false);
  assert.equal(d.rec().open && d.recs.length > 1, false, "the answer asked for before the last step is not used");
  d.asked[2](false);
  assert.equal(d.rec().open, true);
});

test("fixed rule 3: an answer that never comes does not keep the reply from being spoken", () => {
  const c = chat({ ask: "later" });
  c.v.enter();
  c.asked[0](false);
  c.box.text = "read it to me";
  c.send();
  c.reply("The letter is two pages long. ");
  c.clock.pass(4_000);
  assert.deepEqual(c.speaker.said, ["The letter is two pages long."]);
  assert.equal(c.rec().open, false);
});

test("in a held chat it does not listen for an interruption unless on the device", () => {
  const c = chat({ held: true, local: false });
  c.v.enter();
  c.box.text = "read it to me";
  c.send();
  c.reply("The letter is two pages long. ");
  assert.equal(c.v.view().phase, "speaking");
  assert.equal(c.recs.length, 0);
  assert.equal(c.v.view().message, words.speaking);
});

test("where the browser can recognize on the device it is asked to, and voice.mode_on_device off leaves it to the browser", () => {
  const on = chat({ local: true });
  on.v.enter();
  assert.equal(on.rec().local, true);
  const off = chat({ local: true, settings: { onDevice: false } });
  off.v.enter();
  assert.equal(off.rec().local, false);
});

test("only a voice on the device speaks; with none the reply is shown and not spoken", () => {
  const c = chat();
  c.speaker.list = [{ name: "Cloud Aria", lang: "en-GB", local: false, default: true }];
  c.v.enter();
  c.rec().hear(0, "hello there", true);
  c.clock.pass(1_800);
  assert.equal(c.v.view().message, words.replyingUnspoken, "it says the reply will be shown and not spoken");
  c.reply("Hello. ");
  c.end("Hello. How can I help?");
  assert.deepEqual(c.speaker.said, [], "the cloud's voice is never used");
  assert.equal(c.v.view().phase, "listening");
});

test("a browser with no voice at all still listens and sends", () => {
  const c = chat({ speaker: "none" });
  c.v.enter();
  c.rec().hear(0, "hello there", true);
  c.clock.pass(1_800);
  assert.deepEqual(c.box.sent, ["hello there"]);
  c.end("Hello.");
  assert.equal(c.v.view().phase, "listening");
});

test("pickVoice takes only a voice on the device: the one named, then the language's, then the device's own", () => {
  const voices: Voice[] = [
    { name: "Cloud Aria", lang: "en-GB", local: false, default: true },
    { name: "Harbour", lang: "en-GB", local: true, default: false },
    { name: "Pier", lang: "en-US", local: true, default: true },
    { name: "Quay", lang: "fr-FR", local: true, default: false },
  ];
  assert.equal(pickVoice(voices, "", "en-GB")?.name, "Harbour");
  assert.equal(pickVoice(voices, "", "en-AU")?.name, "Pier", "the same language from elsewhere, the device's default first");
  assert.equal(pickVoice(voices, "quay", "en-GB")?.name, "Quay", "the voice named in voice.speak_voice");
  assert.equal(pickVoice(voices, "Cloud Aria", "en-GB")?.name, "Harbour", "a cloud voice is not taken even by name");
  assert.equal(pickVoice(voices, "", "de-DE")?.name, "Pier", "no voice of the language: the device's default");
  assert.equal(pickVoice(voices, "", "")?.name, "Pier");
  assert.equal(pickVoice([voices[0]], "", "en-GB"), undefined);
  assert.equal(pickVoice([], "", "en-GB"), undefined);
});

test("the voice is asked for at the speed of voice.speak_rate", () => {
  const c = chat({ settings: { rate: 1.25, voice: "Quay" } });
  c.v.enter();
  c.box.text = "bonjour";
  c.send();
  c.end("Bonjour.");
  assert.deepEqual(c.speaker.spoken, [{ text: "Bonjour.", voice: "Quay", rate: 1.25 }]);
});

test("a browser that will not speak while it listens is spoken to without listening from then on", () => {
  const c = chat();
  c.v.enter();
  c.rec().hear(0, "read me the forecast", true);
  c.clock.pass(1_800);
  c.reply("Rain until noon, then bright spells. ");
  const ear = c.rec();
  assert.equal(ear.open, true);
  c.clock.pass(4_000); // the voice never said it started
  assert.equal(ear.open, false, "the recognizer is closed");
  assert.deepEqual(c.speaker.said, ["Rain until noon, then bright spells.", "Rain until noon, then bright spells."], "and the piece is said again");
  assert.equal(c.v.view().message, words.speaking);
  const opened = c.recs.length;
  c.reply("Rain until noon, then bright spells. Wind from the west. ");
  c.speaker.finish();
  assert.equal(c.recs.length, opened, "it no longer listens beside the voice");
  assert.equal(c.speaker.said.at(-1), "Wind from the west.");
});

test("a voice that does not start at all leaves the reply on the screen and says so", () => {
  const c = chat({ settings: { interrupt: false } });
  c.v.enter();
  c.rec().hear(0, "read me the forecast", true);
  c.clock.pass(1_800);
  c.reply("Rain until noon, then bright spells. ");
  c.clock.pass(4_000);
  assert.equal(c.v.view().message, words.voiceFailed);
  assert.equal(c.v.view().problem, true);
  c.end("Rain until noon, then bright spells. Wind from the west.");
  assert.equal(c.speaker.said.length, 1, "it does not try the rest");
  assert.equal(c.v.view().phase, "listening");
  assert.equal(c.v.view().message, words.voiceFailed, "it says so until a word is heard");
  c.rec().hear(0, "thanks", false);
  assert.equal(c.v.view().message, words.listening);
});

test("the browser refusing to speak before a press says so, and the reply is not skipped silently", () => {
  const c = chat({ settings: { interrupt: false } });
  c.v.enter();
  c.box.text = "hello";
  c.send();
  c.reply("Hello there, how are you. ");
  c.speaker.now?.error("not-allowed");
  assert.equal(c.v.view().message, words.voiceFailed);
  assert.equal(c.v.view().problem, true);
});

test("the control pauses listening and starts it again; a pause sends nothing by itself", () => {
  const c = chat();
  c.v.enter();
  assert.equal(c.v.view().action, "pause");
  c.rec().hear(0, "remind me", true);
  c.rec().hear(1, "to call", false);
  c.v.tap();
  assert.equal(c.v.view().phase, "paused");
  assert.equal(c.v.view().action, "resume");
  assert.equal(c.v.view().message, words.paused);
  assert.equal(c.box.text, "remind me to call", "the words still being heard are kept");
  c.clock.pass(60_000);
  assert.deepEqual(c.box.sent, [], "paused, nothing is sent until the person sends or speaks on");
  c.v.tap();
  assert.equal(c.v.view().phase, "listening");
  assert.equal(c.speaker.primed, 2, "a press wakes the voice again");
  c.rec().hear(0, "the harbour office", true);
  c.clock.pass(1_800);
  assert.deepEqual(c.box.sent, ["remind me to call the harbour office"]);
});

test("the person's own Send while it listens sends the box at once, and the reply is spoken", () => {
  const c = chat();
  c.v.enter();
  c.rec().hear(0, "is the bridge open", true);
  c.send(); // the composer's send button
  assert.deepEqual(c.box.sent, ["is the bridge open"]);
  assert.equal(c.v.view().phase, "replying");
  assert.equal(c.rec().open, false);
  c.end("Yes, until ten.");
  assert.deepEqual(c.speaker.said, ["Yes, until ten."]);
  c.clock.pass(5_000);
  assert.deepEqual(c.box.sent, ["is the bridge open"], "and it is not sent twice");
});

test("typing in the box pauses it, and nothing is sent for the person", () => {
  const c = chat();
  c.v.enter();
  c.rec().hear(0, "meet at the", true);
  c.rec().hear(1, "quay", false);
  c.v.typed();
  assert.equal(c.v.view().phase, "paused");
  assert.equal(c.v.view().message, words.typed);
  assert.equal(c.box.text, "meet at the", "what was still being heard is left out");
  c.clock.pass(10_000);
  assert.deepEqual(c.box.sent, []);
});

test("silence for voice.mode_idle pauses it; the browser ending a session before that is listened through", () => {
  const c = chat();
  c.v.enter();
  const first = c.rec();
  c.clock.pass(30_000);
  first.fail("no-speech");
  first.ended();
  assert.equal(c.recs.length, 2, "the browser ended it after silence: it listens again");
  assert.equal(c.v.view().phase, "listening");
  c.clock.pass(90_000);
  assert.equal(c.v.view().phase, "paused");
  assert.equal(c.v.view().message, words.idle(120_000));
  assert.equal(c.rec().open, false, "the microphone is not left on");
  const never = chat({ settings: { idleMs: 0 } });
  never.v.enter();
  never.clock.pass(3_600_000);
  assert.equal(never.v.view().phase, "listening", "0s never pauses for silence");
});

test("words heard before the browser ended a session are kept and sent", () => {
  const c = chat();
  c.v.enter();
  c.clock.pass(5_000);
  c.rec().hear(0, "book the nine", false);
  c.rec().ended();
  assert.equal(c.box.text, "book the nine");
  assert.equal(c.v.view().phase, "listening");
  c.clock.pass(1_800);
  assert.deepEqual(c.box.sent, ["book the nine"]);
});

test("a refused microphone pauses it with the reason, and a recognizer that keeps ending at once stops being started", () => {
  const c = chat();
  c.v.enter();
  c.rec().fail("not-allowed");
  assert.equal(c.v.view().phase, "paused");
  assert.equal(c.v.view().problem, true);
  assert.equal(c.v.view().message, errorWords("not-allowed", "en-GB"));
  assert.equal(c.recs.length, 1);

  const loop = chat();
  loop.v.enter();
  loop.rec().ended();
  loop.rec().ended();
  loop.rec().ended();
  assert.equal(loop.recs.length, 3, "it is not started for ever");
  assert.equal(loop.v.view().message, words.stopped);
});

test("a message that was not sent is said so, and stays in the box", () => {
  const c = chat();
  c.v.enter();
  c.rec().hear(0, "hello", true);
  c.tell({ busy: true }); // the chat is opening: the composer cannot send
  c.clock.pass(1_800);
  assert.equal(c.v.view().message, words.heardWaiting);
  c.tell({ busy: false });
  assert.deepEqual(c.box.sent, ["hello"]);

  // A composer whose send does nothing (the new chat could not be made).
  const d = chat({ deaf: true });
  d.v.enter();
  d.rec().hear(0, "hello", true);
  d.clock.pass(1_800);
  assert.equal(d.v.view().message, words.sending);
  d.clock.pass(4_000);
  assert.equal(d.v.view().phase, "paused");
  assert.equal(d.v.view().message, words.notSent);
  assert.equal(d.v.view().problem, true);
  assert.equal(d.box.text, "hello");
});

test("a reply that failed is said so and it stops, for the person to look", () => {
  const c = chat();
  c.v.enter();
  c.rec().hear(0, "hello", true);
  c.clock.pass(1_800);
  c.end("", "t1", true);
  assert.equal(c.v.view().phase, "paused");
  assert.equal(c.v.view().message, words.failed);
});

test("started while a reply arrives, it speaks only what comes after", () => {
  const c = chat();
  c.tell({ busy: true, turn: { key: "t1", text: "The first part was read on the screen. ", steps: 1, active: true, failed: false } });
  c.v.enter();
  assert.equal(c.v.view().phase, "replying");
  c.end("The first part was read on the screen. The second part is spoken.");
  assert.deepEqual(c.speaker.said, ["The second part is spoken."]);
});

test("leaving stops the microphone and the voice at once, and nothing more is sent or spoken", () => {
  const c = chat();
  c.v.enter();
  c.rec().hear(0, "do not send this", true);
  c.v.leave();
  assert.equal(c.v.view().on, false);
  assert.equal(c.v.view().phase, "off");
  assert.equal(c.rec().open, false);
  c.clock.pass(10_000);
  assert.deepEqual(c.box.sent, []);
  assert.equal(c.box.text, "do not send this", "the box is the person's");
  // A reply that arrives after leaving is not spoken.
  c.send();
  c.end("Understood.");
  assert.deepEqual(c.speaker.said, []);

  const s = chat();
  s.v.enter();
  s.box.text = "tell me a story";
  s.send();
  s.reply("Once there was a lighthouse keeper. ");
  const before = s.speaker.cancels;
  s.v.leave();
  assert.ok(s.speaker.cancels > before, "the voice is cut off");
  s.end("Once there was a lighthouse keeper. She had a cat.");
  assert.equal(s.speaker.said.length, 1);
});

test("a browser without speech recognition, or an address that is not secure, cannot start it and says why", () => {
  const none = chat({ make: "none" });
  assert.equal(none.v.view().available, false);
  none.v.enter();
  assert.equal(none.v.view().on, false);
  assert.equal(none.v.view().message, words.unsupported);
  none.v.leave();
  assert.equal(none.v.view().message, "", "pressing the button again puts the sentence away");
  const open = chat({ secure: false });
  open.v.enter();
  assert.equal(open.v.view().message, words.insecure);
  assert.equal(open.recs.length, 0);
});

test("the language of voice.language is asked of the recognizer, and the browser's own when it is empty", () => {
  const own = chat();
  own.v.enter();
  assert.equal(own.rec().lang, "en-GB");
  assert.equal(own.rec().continuous, true);
  const fr = chat({ settings: { language: "fr-FR" } });
  fr.v.enter();
  assert.equal(fr.rec().lang, "fr-FR");
  fr.box.text = "bonjour";
  fr.send();
  fr.end("Bonjour.");
  assert.equal(fr.speaker.spoken[0].voice, "Quay", "and the voice is one of that language");
});

test("with voice.interim off the words still being heard are not shown, and are still sent", () => {
  const c = chat({ settings: { interim: false } });
  c.v.enter();
  c.rec().hear(0, "low tide", false);
  assert.equal(c.v.view().interim, "");
  c.clock.pass(1_800);
  assert.deepEqual(c.box.sent, ["low tide"]);
});

test("replyText is the words of the reply alone: no thinking, no tool call, no result, not the person's message", () => {
  const written = [
    { role: "user", blocks: [{ type: "text", text: "when does the ferry leave" }] },
    { role: "assistant", blocks: [{ type: "thinking", text: "Look at the timetable." }, { type: "text", text: "Let me check." }, { type: "tool_call" }] },
    { role: "user", blocks: [{ type: "tool_result", text: "09:00" }] },
  ];
  assert.equal(replyText(written, [{ type: "thinking", text: "Nine." }, { type: "text", text: "It leaves at nine." }]), "Let me check.\n\nIt leaves at nine.");
  // The same words once the draft is written to the record: what was spoken is not spoken again.
  const later = [...written, { role: "assistant", blocks: [{ type: "text", text: "It leaves at nine." }] }];
  assert.equal(replyText(later, []), "Let me check.\n\nIt leaves at nine.\n\n");
  // Words a tool call follows are whole: their last sentence does not wait for the tool.
  assert.equal(replyText([], [{ type: "text", text: "I will look it up." }, { type: "tool_call" }]), "I will look it up.\n\n");
  assert.deepEqual(nextChunk("I will look it up.\n\n", 0, false), { say: "I will look it up.", to: 20 });
});

test("speakable says the words and not the marks, and does not read code aloud", () => {
  assert.equal(speakable("## The plan\n\nTake the **early** boat, _not_ the late one."), "The plan. Take the early boat, not the late one.");
  assert.equal(speakable("- one\n- [x] two\n* three"), "one two three");
  assert.equal(speakable("See [the timetable](https://ferry.example/times) or https://ferry.example/now."), "See the timetable or a link");
  assert.equal(speakable("Run `make test` first."), "Run make test first.");
  assert.equal(speakable("Here:\n```go\nfmt.Println(1)\n```\nDone."), `Here: ${codeWords} Done.`);
  assert.equal(speakable("```\nnever closed"), codeWords);
  assert.equal(speakable("| Day | Boat |\n| --- | --- |\n| Sunday | 9:00 |"), "Day, Boat. Sunday, 9:00.");
  assert.equal(speakable("> quoted\n\n---\n\nafter"), "quoted after");
  assert.equal(speakable("a <b>bold</b> move ~~gone~~"), "a bold move gone");
});

test("nextChunk waits for a whole sentence, keeps a block of code whole, and says the rest once the reply ends", () => {
  assert.equal(nextChunk("The ferry leaves", 0, false), null);
  assert.deepEqual(nextChunk("The ferry leaves at nine. It takes", 0, false), { say: "The ferry leaves at nine.", to: 25 });
  assert.equal(nextChunk("The ferry leaves at nine. It takes", 25, false), null);
  assert.deepEqual(nextChunk("The ferry leaves at nine. It takes", 25, true), { say: "It takes", to: 34 });
  assert.equal(nextChunk("   ", 0, true), null);
  assert.equal(nextChunk("1. First", 0, false), null, "a list's number is not a sentence");
  const code = "Use this:\n```sh\necho one. two\n";
  assert.deepEqual(nextChunk(code, 0, false), { say: "Use this:", to: 10 }, "nothing inside an open block of code is a place to stop");
  assert.equal(nextChunk(code, 10, false), null);
  const closed = code + "```\nThen run it. ";
  assert.equal(nextChunk(closed, 10, false)?.say, `${codeWords} Then run it.`);
  // Several whole sentences go as one piece while they are short, and a long reply is cut at a sentence.
  assert.equal(nextChunk("One two three four. Five six seven eight. Nine", 0, false)?.say, "One two three four. Five six seven eight.");
  const long = "This sentence is repeated to make a long reply. ".repeat(10);
  const piece = nextChunk(long, 0, true);
  assert.ok(piece && piece.to <= 220 && piece.say.endsWith("reply."), "at most the chunk's length, ending at a sentence");
});

test("isEcho and onlyStops tell the voice's own words and a bare “stop” from a message", () => {
  const spoken = "The tide is going out until four this afternoon.";
  assert.equal(isEcho("the tide is going out", spoken), true);
  assert.equal(isEcho("tide going out until for", spoken), true, "a few words misheard are still the echo");
  assert.equal(isEcho("and tomorrow morning", spoken), false);
  assert.equal(isEcho("", spoken), true);
  assert.equal(onlyStops("Stop."), true);
  assert.equal(onlyStops("okay hold on"), true);
  assert.equal(onlyStops("stop at the bakery"), false);
  assert.equal(onlyStops("okay"), false);
});

test("the settings are read from the registry's list, and a missing or unreadable one draws no button", () => {
  const list = [
    { key: "voice.mode", value: "true" },
    { key: "voice.language", value: " fr-FR " },
    { key: "voice.interim", value: "false" },
    { key: "voice.mode_pause", value: "1.8s" },
    { key: "voice.mode_interrupt", value: "true" },
    { key: "voice.mode_idle", value: "2m" },
    { key: "voice.mode_on_device", value: "true" },
    { key: "voice.speak_voice", value: " Harbour " },
    { key: "voice.speak_rate", value: "9" },
    { key: "voice.mode_start_wait", value: "4s" },
  ];
  assert.deepEqual(readVoiceModeSettings(list), { mode: true, language: "fr-FR", interim: false, pauseMs: 1_800, interrupt: true, idleMs: 120_000, onDevice: true, voice: "Harbour", rate: 2, startWaitMs: 4_000 });
  for (const s of list) {
    assert.equal(readVoiceModeSettings(list.filter((x) => x !== s)), undefined, `without ${s.key}`);
  }
  assert.equal(readVoiceModeSettings(list.map((s) => (s.key === "voice.mode_pause" ? { ...s, value: "soon" } : s))), undefined);
  assert.equal(readVoiceModeSettings(list.map((s) => (s.key === "voice.speak_rate" ? { ...s, value: "fast" } : s))), undefined);
  assert.equal(durationMs("1m30s"), 90_000);
});
