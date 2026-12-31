// What was done, with how to undo it (P23-02): the shapes and the rules of
// what is shown. Plain functions, with tests in test/doneWords.test.ts.

export type Thing = {
  id: string;
  chat_id: string;
  chat_title: string;
  turn_id: string;
  tool: string;
  /** What was done, in a few words. */
  did: string;
  /** How often the reply did it, for a connector's tool that says nothing of what it did. */
  times: number;
  state: "can" | "cannot" | "undone";
  /** What undoing it does, why it cannot be undone, or what the undo did. */
  says: string;
  /** Undoing it reaches other people, so it is asked once more. */
  tells: boolean;
  /** Belongs on the whole list and not under the reply. */
  quiet: boolean;
  at: string;
  undone?: string;
};

export type DonePage = { things: Thing[]; next?: number };

/** What is shown under one reply, in the order it was done. */
export function underReply(things: Thing[], turnId: string | undefined): Thing[] {
  if (!turnId) return [];
  return things.filter((t) => t.turn_id === turnId && !t.quiet).reverse();
}

export function withThing(things: Thing[], got: Thing): Thing[] {
  return things.map((t) => (t.id === got.id ? got : t));
}

/** The line itself, with how often when it was more than once. */
export function didWords(t: Pick<Thing, "did" | "times">): string {
  return t.times > 1 ? `${t.did.replace(/\.$/, "")}, ${t.times} times` : t.did;
}

const two = (n: number) => String(n).padStart(2, "0");

/** The person's own day of a time, YYYY-MM-DD. */
export function dayOf(at: string): string {
  const d = new Date(at);
  return `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}`;
}

/** The list by day, the newest first. */
export function byDay(things: Thing[]): { day: string; things: Thing[] }[] {
  const out: { day: string; things: Thing[] }[] = [];
  for (const t of things) {
    const day = dayOf(t.at);
    const last = out[out.length - 1];
    if (last?.day === day) last.things.push(t);
    else out.push({ day, things: [t] });
  }
  return out;
}
