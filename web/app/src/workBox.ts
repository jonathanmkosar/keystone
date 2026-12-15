// What the closed work box of a reply says on its one line: the thinking
// and the tool calls between two stretches of text are one box, closed
// until the person opens it. While the reply runs, the line is what is
// happening now; once it is done, a summary: how long it thought and how
// many tools it used, or the one tool's own line when there was only one.
// WorkBox.tsx draws it; steps.ts writes each tool's lines.

export type WorkEntry =
  | { kind: "thinking"; running: boolean; seconds?: number }
  // line.failed is what could not be done ("Could not read your calendar"),
  // for a tool that failed outright; absent for one that was not run, was
  // declined or was stopped, which reads as what was asked (decision 1014).
  | { kind: "tool"; running: boolean; failed?: boolean; waiting?: boolean; line: { running: string; asked: string; done: string; failed?: string } };

function seconds(n: number): string {
  const whole = Math.max(1, Math.round(n));
  return whole === 1 ? "1 second" : `${whole} seconds`;
}

/** The box's line. live: the reply is still being written. */
export function workLabel(entries: WorkEntry[], live: boolean): string {
  const last = entries[entries.length - 1];
  if (live && last && last.running) {
    if (last.kind === "thinking") return "Thinking";
    return last.waiting ? `${last.line.asked}: waiting for you` : last.line.running;
  }
  const tools = entries.filter((e): e is Extract<WorkEntry, { kind: "tool" }> => e.kind === "tool");
  const thoughts = entries.filter((e): e is Extract<WorkEntry, { kind: "thinking" }> => e.kind === "thinking");
  const failed = tools.filter((t) => t.failed).length;
  const timed = thoughts.filter((t) => t.seconds !== undefined);
  const thought = thoughts.length === 0 ? "" : timed.length > 0 ? `Thought for ${seconds(timed.reduce((n, t) => n + (t.seconds ?? 0), 0))}` : "Thought";
  let used = "";
  if (tools.length === 1) used = tools[0].failed ? (tools[0].line.failed ?? tools[0].line.asked) : tools[0].line.done;
  else if (tools.length > 1) used = `Used ${tools.length} tools`;
  if (thought !== "" && used !== "") used = tools.length === 1 ? used.charAt(0).toLowerCase() + used.slice(1) : `used ${tools.length} tools`;
  const parts = [thought, used].filter(Boolean);
  let label = parts.join(", ") || "Worked";
  if (failed > 0 && tools.length > 1) label += ` (${failed} failed)`;
  return label;
}

// A reply's work is one box (the owner, December 2, 2026: a reply that
// thought, said a line, used tools and thought again showed two boxes).
// gatherWork says where the box is drawn and what is in it: every step of
// the reply, in order, and the short lines the model said between steps
// ("Let me check the weather."), which are part of the working, not of the
// answer. Text longer than saidChars, or of more than one paragraph, is the
// answer's and stays in its place under the box. Text before the first step
// and after the last is never taken in.

export type GatherPart<S> = { kind: string; steps?: S[]; text?: string };
export type WorkRow<S> = { kind: "step"; step: S } | { kind: "said"; text: string };
export type Gathered<S> = {
  /** The part the box is drawn at: the reply's first with steps. -1 when it has none. */
  at: number;
  rows: WorkRow<S>[];
  /** The parts drawn inside the box and so not in their own place. */
  inBox: Set<number>;
};

/** saidChars is the interface.work_box_said_chars setting; 0 takes no text in. */
export function gatherWork<S>(parts: readonly GatherPart<S>[], saidChars: number): Gathered<S> {
  const withSteps = parts.map((p, i) => (p.kind === "steps" ? i : -1)).filter((i) => i >= 0);
  const out: Gathered<S> = { at: withSteps.length > 0 ? withSteps[0] : -1, rows: [], inBox: new Set() };
  if (out.at < 0) return out;
  const last = withSteps[withSteps.length - 1];
  for (let i = out.at; i <= last; i++) {
    const p = parts[i];
    if (p.kind === "steps") {
      for (const step of p.steps ?? []) out.rows.push({ kind: "step", step });
      continue;
    }
    if (p.kind !== "text") continue;
    const text = (p.text ?? "").trim();
    if (text === "" || text.length > saidChars || /\n\s*\n/.test(text)) continue;
    out.rows.push({ kind: "said", text });
    out.inBox.add(i);
  }
  return out;
}
