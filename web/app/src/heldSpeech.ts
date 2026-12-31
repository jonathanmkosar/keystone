// Fixed rule 3 for speech (P10-02, decision 1066), for voice mode and for
// dictation alike: what the browser can do on the device, and whether a chat
// holds content from a sensitive space, asked of the server afresh. A
// recognizer that sends audio to the browser's maker is not opened in a chat
// that is held, nor in one the server could not answer for. This file only
// reads; it opens no microphone.

import { chatModel, readProject } from "./api";
import type { Live } from "./turns";

type Made = { prototype: object; available?: (o: { langs: string[]; processLocally: boolean }) => Promise<string> };
type Speech = { SpeechRecognition?: Made; webkitSpeechRecognition?: Made };

const PROJECT = "project:";

/** Names the chat a project's page will make with its first message, for askHeld. */
export function inProject(id: string): string {
  return PROJECT + id;
}

/**
 * Asks the browser whether it recognizes a language on the device, and says
 * so with then(true). One that cannot say is taken not to: then is not called.
 */
export function askOnDevice(language: string, then: (onDevice: boolean) => void) {
  const w = window as unknown as Speech;
  const made = w.SpeechRecognition ?? w.webkitSpeechRecognition;
  if (!made || !("processLocally" in made.prototype) || typeof made.available !== "function" || language === "") return;
  made.available({ langs: [language], processLocally: true }).then(
    (state) => then(state === "available"),
    () => {},
  );
}

/**
 * Asks the server whether a chat holds content from a sensitive space; the
 * answer is undefined when it could not be told. A chat that is not made yet
 * (undefined) holds nothing, unless it will be made in a project
 * (inProject), whose sensitive files every one of its chats is given. The server marks a chat held before it gives a
 * model the content, so an answer asked for after a reply began to be written
 * covers all of it.
 */
export function askHeld(chat: string | undefined, answer: (held: boolean | undefined) => void) {
  if (chat === undefined) {
    answer(false);
    return;
  }
  if (chat.startsWith(PROJECT)) {
    readProject(chat.slice(PROJECT.length)).then(
      (p) => answer(p.files.some((f) => f.sensitive)),
      () => answer(undefined),
    );
    return;
  }
  chatModel(chat).then(
    (c) => answer(c.held === true),
    () => answer(undefined),
  );
}

/** How many steps a turn has taken so far: its blocks and its tools' results. Each may have made the chat held. */
export function stepsOf(live: Live | undefined): number {
  if (!live) return 0;
  return live.written.reduce((n, m) => n + m.blocks.length, 0) + live.draft.length + Object.keys(live.results).length;
}
