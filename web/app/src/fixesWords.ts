// What went wrong and what was done about it (P27-01): the shapes and the
// rules of what is shown. Plain functions, with tests in
// test/fixesWords.test.ts.

export type Words = { name: string; when: string; instructions: string };

export type Fix = {
  fact?: { was: string; is: string };
  skill?: Words;
  /** Absent for a new skill. */
  skill_was?: Words;
  setting?: { key: string; title: string; value: string; was: string };
  /** The request the fix was tried with, and what the try was held to. */
  said?: string;
  checks?: string;
  /** What is said of a fault of Keystone's own. */
  write_up?: string;
};

export type FixThing = {
  id: string;
  how: string;
  chat_id: string;
  chat_title: string;
  what: string;
  note?: string;
  times: number;
  state: "new" | "looked" | "proposed" | "fixed" | "declined";
  cause?: string;
  says?: string;
  fix: Fix;
  last: string;
};

export type FixCase = { id: string; skill: string; said: string; says: string; ok: boolean; ran?: string };

export type Fixes = { on: boolean; things: FixThing[]; cases: FixCase[] };

/** Where a thing stands, in a word or three. */
export function standing(t: Pick<FixThing, "state" | "cause">): string {
  if (t.state === "proposed") return "Waits for your yes";
  if (t.state === "fixed") return "Fixed";
  if (t.state === "new") return "Not looked at yet";
  if (t.cause === "outside") return "Not Keystone";
  if (t.cause === "bug") return "Keystone’s own fault";
  return "Nothing to change";
}

export type Line = { text: string; is: "same" | "new" | "gone" };

/** A skill's steps as they would be, with the lines that go and those that come. */
export function changedLines(was: string, is: string): Line[] {
  const a = was === "" ? [] : was.split("\n");
  const b = is.split("\n");
  // The longest run of lines the two share, so that a moved word is one line.
  const most: number[][] = Array.from({ length: a.length + 1 }, () => new Array<number>(b.length + 1).fill(0));
  for (let i = a.length - 1; i >= 0; i--) {
    for (let j = b.length - 1; j >= 0; j--) most[i]![j] = a[i] === b[j] ? most[i + 1]![j + 1]! + 1 : Math.max(most[i + 1]![j]!, most[i]![j + 1]!);
  }
  const out: Line[] = [];
  let i = 0;
  let j = 0;
  while (i < a.length || j < b.length) {
    if (i < a.length && j < b.length && a[i] === b[j]) {
      out.push({ text: a[i]!, is: "same" });
      i++;
      j++;
    } else if (i < a.length && (j >= b.length || most[i + 1]![j]! >= most[i]![j + 1]!)) out.push({ text: a[i++]!, is: "gone" });
    else out.push({ text: b[j++]!, is: "new" });
  }
  return out;
}

/** What waits for an answer first, then the rest as it came: newest first. */
export function inOrder(things: FixThing[]): FixThing[] {
  return [...things.filter((t) => t.state === "proposed"), ...things.filter((t) => t.state !== "proposed")];
}

/** What a yes does, on its button. */
export function yesWords(f: Fix): string {
  if (f.skill) return f.skill_was ? "Change the skill" : "Keep the skill";
  if (f.setting) return "Change the setting";
  return "Correct it";
}
