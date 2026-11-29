// Words for web search providers (P7-08), as plain functions the screens
// and the step row share and a test reads (test/searchWords.test.ts).

export type Tone = "ok" | "warn" | "bad" | "idle";

/** A state in words, with the tone of its pill. */
export function searchStateWords(state: string, enabled = true): { text: string; tone: Tone } {
  if (!enabled) return { text: "Off", tone: "idle" };
  switch (state) {
    case "ready":
      return { text: "Ready", tone: "ok" };
    case "cooling":
      return { text: "Cooling", tone: "warn" };
    case "out":
      return { text: "Out of quota", tone: "warn" };
    case "failing":
      return { text: "Failing", tone: "bad" };
    case "refused":
      return { text: "Key refused", tone: "bad" };
  }
  return { text: "Not known", tone: "idle" };
}

/** Whether a row should link to where it is changed: a provider out of quota or refusing its key. */
export function needsAttention(state: string, enabled = true): boolean {
  return enabled && (state === "out" || state === "refused");
}

function inWords(t: number, now: number): string {
  const mins = Math.max(0, Math.round((t - now) / 60000));
  if (mins < 1) return "in under a minute";
  if (mins < 60) return `in ${mins} minute${mins === 1 ? "" : "s"}`;
  const hours = Math.round(mins / 60);
  if (hours < 48) return `in about ${hours} hour${hours === 1 ? "" : "s"}`;
  return `on ${new Date(t).toLocaleDateString()}`;
}

function at(iso: string | undefined): number | null {
  if (!iso) return null;
  const t = Date.parse(iso);
  return Number.isNaN(t) || t <= 0 ? null : t;
}

/** The next reset or test of a provider out of the rotation, in words; empty for one that is ready. */
export function nextWords(state: string, until: string | undefined, testDue: string | undefined, now: number): string {
  if (state === "ready") return "";
  if (state === "refused") return "until its key is changed";
  const u = at(until);
  const t = at(testDue);
  if (state === "cooling") return u === null ? "back soon" : `back ${inWords(u, now)}`;
  if (u !== null && (t === null || u <= t)) return `resets ${inWords(u, now)}`;
  if (t !== null) return t <= now ? "tested at the next search" : `tested ${inWords(t, now)}`;
  return "when is not known";
}

/** What is left of a quota, in words. */
export function leftWords(left: number | undefined, from: string | undefined, monthly = 0): string {
  if (left === undefined || left === null) return monthly > 0 ? `of ${monthly}, not known` : "not known";
  const of = monthly > 0 ? ` of ${monthly}` : "";
  return `${left}${of}${from === "provider" ? ", as the provider says" : from === "count" ? ", by Keystone's count" : ""}`;
}

/** Dollars from millionths of a dollar: "$0.12", or "$0" for nothing. */
export function dollarsOf(micros: number): string {
  if (!micros) return "$0";
  const d = micros / 1e6;
  return d < 0.01 ? "under $0.01" : `$${d.toFixed(2)}`;
}

/** A provider that was tried and passed over before the one that answered. */
export type Passed = { name: string; why: string };

/** Who answered a web search, from its result's last line, which internal/tools/web writes ("Answered by brave, after tavily (out of quota)."). */
export function answeredBy(result: string | undefined): { by: string; after: Passed[] } | null {
  if (!result) return null;
  const lines = result.replace(/\r\n/g, "\n").replace(/\n+$/, "").split("\n");
  const m = /^Answered by ([a-z0-9][a-z0-9_-]*)(?:, after (.+))?\.$/.exec(lines[lines.length - 1] ?? "");
  if (!m) return null;
  const after: Passed[] = [];
  if (m[2]) {
    for (const part of m[2].split(", ")) {
      const pm = /^([a-z0-9][a-z0-9_-]*) \(([a-z ]+)\)$/.exec(part);
      if (!pm) return null;
      after.push({ name: pm[1], why: pm[2] });
    }
  }
  return { by: m[1], after };
}

/** The step row's words for who answered, only when it was not the first tried: "from brave, after tavily (out of quota)". */
export function answeredWords(result: string | undefined): string {
  const a = answeredBy(result);
  if (!a || a.after.length === 0) return "";
  return `from ${a.by}, after ${a.after.map((p) => `${p.name} (${p.why})`).join(", ")}`;
}

/** A list with one name moved up (-1) or down (+1); the same list when it cannot move. */
export function moved(names: string[], name: string, by: -1 | 1): string[] {
  const i = names.indexOf(name);
  const j = i + by;
  if (i < 0 || j < 0 || j >= names.length) return names;
  const out = [...names];
  [out[i], out[j]] = [out[j], out[i]];
  return out;
}

/** A number typed in a field: a whole number of 0 or more, or 0 for nothing. */
export function wholeOf(text: string): number {
  const n = Math.floor(Number(text));
  return Number.isFinite(n) && n > 0 ? n : 0;
}
