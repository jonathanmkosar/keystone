// The words of the Skills and Hooks screens (P26). No imports that run, so
// the tests can use it as it is.

import type { Hook, Skill } from "./skillCalls";

/** How long ago, in plain words. */
export function ago(iso: string | undefined, now: number): string {
  const t = iso ? Date.parse(iso) : NaN;
  if (!Number.isFinite(t)) return "";
  const m = Math.max(0, Math.round((now - t) / 60000));
  if (m < 1) return "just now";
  if (m < 60) return `${m} min ago`;
  const h = Math.round(m / 60);
  return h < 48 ? `${h} h ago` : `${Math.round(h / 24)} days ago`;
}

/** The quiet line under a skill: how often it was used, and when last. */
export function skillUse(s: Pick<Skill, "loads" | "last_loaded">, now: number): string {
  if (s.loads === 0) return "Not used yet";
  return `Used ${s.loads === 1 ? "once" : `${s.loads.toLocaleString("en-US")} times`}, last ${ago(s.last_loaded, now)}`;
}

/** The quiet line under a hook: how often it did something, and what it did last. */
export function hookUse(h: Pick<Hook, "runs" | "last">, now: number): string {
  if (h.runs === 0 || !h.last) return "Nothing yet";
  const did = h.last.did === "stop" ? "Stopped" : "Noted";
  return `${did} ${h.last.tool} ${ago(h.last.at, now)}${h.runs > 1 ? `, ${h.runs.toLocaleString("en-US")} in all` : ""}`;
}

/** Words typed one on a line, or with commas between, as a hook looks for them. */
export function wordsOf(text: string): string[] {
  return text
    .split(/[\n,]/)
    .map((w) => w.trim())
    .filter((w) => w !== "");
}

/** Whether what was pasted is a whole SKILL.md. */
export function isSkillFile(text: string): boolean {
  return /^\s*---\r?\n[\s\S]*?\n---/.test(text);
}
