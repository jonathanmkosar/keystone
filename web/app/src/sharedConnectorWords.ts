// Words for the admin's connectors (P7-10), as plain functions the screens
// share and a test reads (test/sharedConnectorWords.test.ts).

export type ConnectorState = "ready" | "cooling" | "out" | "failing" | "refused";

export type Tone = "ok" | "warn" | "bad" | "idle";

/** A state in words, with the tone of its pill. */
export function connectorStateWords(state: string, enabled = true): { text: string; tone: Tone } {
  if (!enabled) return { text: "Off", tone: "idle" };
  switch (state) {
    case "ready":
      return { text: "Ready", tone: "ok" };
    case "cooling":
      return { text: "Cooling", tone: "warn" };
    case "out":
      return { text: "Out of calls", tone: "warn" };
    case "failing":
      return { text: "Failing", tone: "bad" };
    case "refused":
      return { text: "Token refused", tone: "bad" };
  }
  return { text: "Not known", tone: "idle" };
}

/** When a connector that takes no calls is back, in words. */
export function backWords(state: string, back: string | undefined, now: number): string {
  if (state === "refused") return "until its token is changed";
  if (!back) return state === "ready" ? "" : "when is not known";
  const t = new Date(back).getTime();
  if (Number.isNaN(t)) return "";
  const mins = Math.max(0, Math.round((t - now) / 60000));
  if (mins < 1) return "back in under a minute";
  if (mins < 60) return `back in ${mins} minute${mins === 1 ? "" : "s"}`;
  const hours = Math.round(mins / 60);
  if (hours < 48) return `back in about ${hours} hour${hours === 1 ? "" : "s"}`;
  return `back on ${new Date(t).toLocaleDateString()}`;
}

/** A count against a limit and its cap: "12 of 80 (100 less the reserve)". */
export function againstWords(used: number, limit: number, cap: number): string {
  if (!limit) return `${used}`;
  if (cap && cap !== limit) return `${used} of ${cap} (${limit} less the reserve)`;
  return `${used} of ${limit}`;
}

/** The share of a cap used, 0 to 100, for a bar; null with no limit. */
export function usedPercent(used: number, cap: number): number | null {
  if (!cap) return null;
  return Math.min(100, Math.floor((used * 100) / cap));
}

/** Names typed as a list: split on commas and spaces, deduplicated, in order. */
export function namesOf(text: string): string[] {
  const out: string[] = [];
  for (const n of text.split(/[\s,;]+/)) {
    const v = n.trim();
    if (v && !out.includes(v)) out.push(v);
  }
  return out;
}

/** A person's general_off with one name switched on or off. */
export function withSwitch(text: string, name: string, off: boolean): string {
  const names = namesOf(text).filter((n) => n !== name);
  if (off) names.push(name);
  return names.join(", ");
}
