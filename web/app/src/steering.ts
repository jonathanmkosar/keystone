// A message sent while a reply is being written (phase 24): what is drawn
// of it until the reply has read it. docs/architecture/steering.md has the
// server's side. No imports that run, so the tests can use it as it is.

import type { Steer } from "./api";

/** A message on its way into a reply. local is its key before the server has named it; problem says it was not sent. */
export type Waiting = Steer & { problem?: string };

/** The waiting messages with one more told of, or one that is no longer waiting. */
export function withSteer(waiting: readonly Waiting[], s: Steer): Waiting[] {
  // sent stays until the chat is read again and holds the turn that answers it.
  const shown = s.status === "waiting" || s.status === "sent";
  const at = waiting.findIndex((w) => w.id === s.id);
  if (!shown) return waiting.filter((w) => w.id !== s.id);
  return at < 0 ? [...waiting, s] : waiting.map((w, i) => (i === at ? s : w));
}

/** The line under a waiting message. */
export function waitWords(w: Pick<Waiting, "id" | "how" | "status" | "problem">): string {
  if (w.problem) return w.problem;
  if (w.id.startsWith("local-")) return "Sending";
  if (w.status === "sent") return "Answered next";
  if (w.how === "stop") return "Stopping the reply first";
  if (w.how === "after") return "Answered after this reply";
  return "Joins at the next step";
}

/** Whether the person can still send it now, or take it back. */
export function canChange(w: Pick<Waiting, "id" | "how" | "status" | "problem">): boolean {
  return !w.problem && w.status === "waiting" && w.how !== "stop" && !w.id.startsWith("local-");
}
