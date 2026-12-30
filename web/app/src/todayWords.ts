// The words of the Today page (P22-07, P22-09), as plain functions.

import type { BriefItem, BriefKind, Check, CheckItem, LeftOut, StateItem, Today, Verdict } from "./briefCalls";

const weekdays = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];
const months = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];

const at = (day: string) => {
  const [y, m, d] = day.split("-").map(Number);
  return new Date(Date.UTC(y, (m ?? 1) - 1, d));
};

/** Whole days from one day to another; below 0 for one before. */
export function daysUntil(day: string, today: string): number {
  return Math.round((at(day).getTime() - at(today).getTime()) / 86_400_000);
}

/** "Wednesday, December 2". */
export function longDay(day: string): string {
  const d = at(day);
  return `${weekdays[d.getUTCDay()]}, ${months[d.getUTCMonth()]} ${d.getUTCDate()}`;
}

/** A day said from today: "today", "Friday", "3 days ago", "Dec 20". */
export function nearDay(day: string, today: string): string {
  const n = daysUntil(day, today);
  if (n === 0) return "today";
  if (n === 1) return "tomorrow";
  if (n === -1) return "yesterday";
  if (n < 0 && n > -31) return `${-n} days ago`;
  const d = at(day);
  if (n > 0 && n < 7) return weekdays[d.getUTCDay()];
  const short = `${months[d.getUTCMonth()].slice(0, 3)} ${d.getUTCDate()}`;
  return day.slice(0, 4) === today.slice(0, 4) ? short : `${short}, ${day.slice(0, 4)}`;
}

/** 09:00 as "9:00 AM". */
export function clock(time: string): string {
  const [h, m] = time.split(":").map(Number);
  return `${h % 12 === 0 ? 12 : h % 12}:${String(m).padStart(2, "0")} ${h < 12 ? "AM" : "PM"}`;
}

/** What is beside a line: its time, or the day it is due. */
export function besideWords(item: Pick<BriefItem, "kind" | "at">, today: string): string {
  if (item.kind === "today" || item.kind === "tomorrow") return item.at ? clock(item.at) : "All day";
  if (item.kind === "overdue" || item.kind === "due") return item.at ? nearDay(item.at, today) : "";
  return "";
}

export type Part = { name: string; items: BriefItem[] };

const parts: { name: string; kinds: BriefKind[] }[] = [
  { name: "On your calendar", kinds: ["today"] },
  { name: "Due", kinds: ["overdue", "due"] },
  { name: "Came in", kinds: ["news"] },
  { name: "Is this right?", kinds: ["ask"] },
  { name: "Tomorrow", kinds: ["tomorrow"] },
  { name: "Turned down", kinds: ["note"] },
  { name: "Went wrong", kinds: ["problem"] },
];

/** The brief's lines by part, leaving out the parts with none the lines dismissed and those left out. */
export function partsOf(items: BriefItem[]): Part[] {
  return parts.map((p) => ({ name: p.name, items: items.filter((i) => p.kinds.includes(i.kind) && i.tap !== "dismissed" && !i.left_out) })).filter((p) => p.items.length > 0);
}

/** How many lines still want the person: not the calendar's, and none that was pressed. */
export function waitingIn(items: BriefItem[]): number {
  return items.filter((i) => !i.tap && !i.left_out && (i.kind === "overdue" || i.kind === "due" || i.kind === "news" || i.kind === "ask")).length;
}

/** The lines that were left out of a brief and are still open. */
export function leftIn(items: BriefItem[]): BriefItem[] {
  return items.filter((i) => i.left_out && !i.tap);
}

/** What "Not again" can stop for a line: what is sent, and what the button says. More than one is a choice. */
export function stopChoices(item: Pick<BriefItem, "kind" | "can">): { what: string; label: string }[] {
  const can = item.can ?? [];
  if (item.kind === "problem" || item.kind === "note") return [];
  if (item.kind === "ask") return can.includes("kind") ? [{ what: "kind", label: "Questions like this" }] : [];
  const out = [{ what: "", label: can.includes("thread") ? "This conversation" : item.kind === "news" || item.kind === "tomorrow" ? "This event" : "This" }];
  if (can.includes("sender")) out.push({ what: "sender", label: "Everything from them" });
  if (can.includes("kind")) out.push({ what: "kind", label: "Tomorrow's calendar" });
  return out;
}

/** The time of day of a moment, on this screen's clock. */
const moment = (iso: string) => {
  const d = new Date(iso);
  return clock(`${d.getHours()}:${String(d.getMinutes()).padStart(2, "0")}`);
};

/** One line under a brief: when mail and the calendar were read, and what waits. */
export function sourcesWords(t: Pick<Today, "sources" | "unsorted">): string {
  const out = t.sources.map((s) => {
    const name = s.name === "gmail" ? "Mail" : "Calendar";
    return s.failing ? `${name} does not answer` : s.read ? `${name} read ${moment(s.read)}` : "";
  });
  if (t.unsorted > 0) out.push(`${t.unsorted} to be sorted`);
  return out.filter(Boolean).join(" · ");
}

/** Under a message that was left out: its subject, and why. */
export function leftWords(l: LeftOut): string {
  return [l.subject || "No subject", l.unsorted ? "Not sorted yet" : (l.why ?? "")].filter(Boolean).join(" · ");
}

const verdicts: { verdict: Verdict; name: string; said: string }[] = [
  { verdict: "file", name: "Leave out", said: "Left out" },
  { verdict: "brief", name: "In the brief", said: "In the brief" },
  { verdict: "today", name: "Today", said: "For the same day" },
];

/** Under a message in the check: where Keystone put it, and its words for it. */
export function saidWords(m: Pick<CheckItem, "said" | "words">): string {
  return [verdicts.find((v) => v.verdict === m.said)?.said, m.words].filter(Boolean).join(" · ");
}

/** The buttons of the check: right as it was, or where it should have gone. */
export function checkChoices(m: Pick<CheckItem, "said">): { verdict: Verdict; label: string }[] {
  return [{ verdict: m.said, label: "Right" }, ...verdicts.filter((v) => v.verdict !== m.said).map((v) => ({ verdict: v.verdict, label: v.name }))];
}

/** What was marked, said under it. */
export function markWords(m: Pick<CheckItem, "said" | "mark">): string {
  return m.mark === m.said ? "Right" : `Should be: ${(verdicts.find((v) => v.verdict === m.mark)?.name ?? "").toLowerCase()}`;
}

/** One line on how the check stands. */
export function checkWords(c: Pick<Check, "marked" | "needed" | "passes" | "belongs" | "filed" | "noise" | "through">): string {
  if (c.marked === 0) return "";
  if (c.marked < c.needed) return `${c.marked} of ${c.needed} marked`;
  return `${c.passes ? "Good enough to trust" : "Not good enough yet"} · ${c.filed} of ${c.belongs} that belong were left out · ${c.through} of ${c.noise} that don't got in`;
}

/** What was done with the briefs of the last fourteen days. */
export function useWords(u: Check["use"]): string {
  return u.briefs === 0 ? "" : `Last 14 days: ${u.briefs} ${u.briefs === 1 ? "brief" : "briefs"} · ${u.done} done · ${u.dismissed} dismissed · ${u.stopped} not again · ${u.wanted} should have been here`;
}

/** What the page says when the day has no brief. */
export function noBriefWords(t: Pick<Today, "on" | "time" | "today">, day: string): string {
  if (day !== t.today) return "No brief was written that day.";
  return t.on ? `Your brief is written at ${clock(t.time)}.` : "The morning brief is off.";
}

/** The card's words on the new chat screen: the next event and what is due. Empty when there is nothing to say. */
export function cardWords(items: BriefItem[], now: string): { main: string; under: string } | undefined {
  const next = items.find((i) => i.kind === "today" && !i.tap && i.at && i.at >= now);
  const waiting = waitingIn(items);
  const due = waiting === 0 ? "" : waiting === 1 ? "1 thing waits for you" : `${waiting} things wait for you`;
  if (next) return { main: `${clock(next.at ?? "")} ${next.line}`, under: due };
  return due ? { main: due, under: "" } : undefined;
}

/** Whose it is and when, under a goal or promise. */
export function underWords(s: StateItem, today: string): string {
  const who = s.kind === "goal" ? "" : s.owes === "me" ? (s.who ? `You told ${s.who}` : "You said you would") : s.who ? `${s.who} told you` : "Promised to you";
  const late = s.due && daysUntil(s.due, today) < 0 && s.status === "open";
  const when = s.due ? `${late ? "was due" : "due"} ${nearDay(s.due, today)}` : s.due_words ? `“${s.due_words}”` : "";
  const line = [who, when, s.stated ? "" : "worked out, not said outright"].filter(Boolean).join(" · ");
  return line.charAt(0).toUpperCase() + line.slice(1);
}

export type StateGroup = { name: string; items: StateItem[] };

/** The open list as the page has it: what Keystone asks about first. */
export function stateGroups(open: StateItem[]): StateGroup[] {
  const sure = open.filter((s) => s.confirmed);
  return [
    { name: "Is this right?", items: open.filter((s) => !s.confirmed) },
    { name: "You promised", items: sure.filter((s) => s.kind === "promise" && s.owes === "me") },
    { name: "Promised to you", items: sure.filter((s) => s.kind === "promise" && s.owes !== "me") },
    { name: "Goals", items: sure.filter((s) => s.kind === "goal") },
  ].filter((g) => g.items.length > 0);
}
