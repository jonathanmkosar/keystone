// What the Scheduled screen says about a schedule and its runs (P8-03).
//
// The server sends every due time in the person's zone, so the JSON text
// carries that zone's offset ("2026-11-27T07:00:00Z", "…-05:00"). Times are
// read from the text itself, never turned into the browser's zone: the
// person sees their zone's clock wherever the browser is.

import type { Recurrence, Schedule, ScheduleRun } from "./api";

type Wall = { year: number; month: number; day: number; hour: number; minute: number; offset: number };

const stamp = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})(?::\d{2}(?:\.\d+)?)?(Z|[+-]\d{2}:\d{2})$/;

/** The wall-clock parts of a time as the server wrote it, and its offset in minutes. */
export function wall(text: string): Wall | null {
  const m = stamp.exec(text);
  if (!m) return null;
  let offset = 0;
  if (m[6] !== "Z") {
    const sign = m[6][0] === "-" ? -1 : 1;
    offset = sign * (Number(m[6].slice(1, 3)) * 60 + Number(m[6].slice(4, 6)));
  }
  return { year: Number(m[1]), month: Number(m[2]), day: Number(m[3]), hour: Number(m[4]), minute: Number(m[5]), offset };
}

const days = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];
const months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

function dayNumber(y: number, m: number, d: number): number {
  return Math.floor(Date.UTC(y, m - 1, d) / 86400000);
}

/** The time of day on the 24-hour clock with no leading zero: "7:00", "18:30", "0:05". */
function clock(w: Wall): string {
  return `${w.hour}:${String(w.minute).padStart(2, "0")}`;
}

function dayWords(w: Wall, now: number): string {
  const here = new Date(now + w.offset * 60000);
  const today = dayNumber(here.getUTCFullYear(), here.getUTCMonth() + 1, here.getUTCDate());
  const that = dayNumber(w.year, w.month, w.day);
  if (that === today) return "today";
  if (that === today + 1) return "tomorrow";
  if (that === today - 1) return "yesterday";
  const weekday = days[new Date(Date.UTC(w.year, w.month - 1, w.day)).getUTCDay()];
  // Within six days either way a weekday names one day only.
  if (Math.abs(that - today) <= 6) return weekday;
  const year = w.year === here.getUTCFullYear() ? "" : ` ${w.year}`;
  return `${weekday} ${w.day} ${months[w.month - 1]}${year}`;
}

/**
 * The day of a time, in the zone it was written in: "today", "tomorrow",
 * "yesterday", the weekday alone within six days either way ("Tuesday"),
 * and past that the weekday with its date ("Tuesday 1 Dec"), with the year
 * when it is not this year's.
 */
export function dayOf(text: string | undefined, now = Date.now()): string {
  const w = text ? wall(text) : null;
  return w ? dayWords(w, now) : "";
}

/**
 * A time as the screen shows it, in the zone it was written in: "today
 * 7:00", "tomorrow 7:00", "Tuesday 7:00", "Tuesday 1 Dec 7:00". The clock
 * is the 24-hour one, with no leading zero.
 */
export function when(text: string | undefined, now = Date.now()): string {
  if (!text) return "";
  const w = wall(text);
  if (!w) return text;
  return `${dayWords(w, now)} ${clock(w)}`;
}

/** A time as a sentence says it: "tomorrow at 7:00", "Tuesday at 7:00". */
export function whenAt(text: string | undefined, now = Date.now()): string {
  if (!text) return "";
  const w = wall(text);
  if (!w) return text;
  return `${dayWords(w, now)} at ${clock(w)}`;
}

/** The time of day of a time as it was written: "7:00". */
export function timeOf(text: string | undefined): string {
  const w = text ? wall(text) : null;
  return w ? clock(w) : "";
}

/** Words with a capital first: "Today 7:00" at the head of a table cell. */
export function capital(words: string): string {
  return words.charAt(0).toUpperCase() + words.slice(1);
}

/**
 * The server's words for a recurrence with each time's leading zero
 * dropped, as the screen writes every time: "Weekdays at 07:00" reads
 * "Weekdays at 7:00". A time from ten o'clock on is left as it is.
 */
export function plainTimes(words: string): string {
  return words.replace(/\b0(\d:[0-5]\d)\b/g, "$1");
}

/** Whether this browser's person reads the clock with AM and PM. */
export const twelve: boolean = new Intl.DateTimeFormat(undefined, { hour: "numeric" }).resolvedOptions().hour12 ?? false;

/**
 * Words with every time of day in them as the person writes one: "Weekdays
 * at 18:30" reads "Weekdays at 6:30 PM" where the clock has AM and PM.
 */
export function clocked(words: string, half = twelve): string {
  if (!half) return plainTimes(words);
  return words.replace(/\b([01]?\d|2[0-3]):([0-5]\d)\b/g, (_, h: string, m: string) => {
    const hour = Number(h);
    return `${hour % 12 === 0 ? 12 : hour % 12}:${m} ${hour < 12 ? "AM" : "PM"}`;
  });
}

/** A day of the month as it is said: 1st, 2nd, 3rd, 11th, 21st. */
export function ordinal(day: number): string {
  const end = day >= 11 && day <= 13 ? "th" : (["th", "st", "nd", "rd"][day % 10] ?? "th");
  return `${day}${end}`;
}

/** How often, in a few words: "Daily at 5:34 AM", "Weekly on Mon and Thu at 6:30 PM". */
export function repeats(r: Recurrence, half = twelve): string {
  const at = r.time ? ` at ${clocked(r.time, half)}` : "";
  switch (r.kind) {
    case "hourly":
      return r.minute ? `Hourly at ${r.minute} past` : "Hourly";
    case "daily":
      return `Daily${at}`;
    case "weekdays":
      return `Weekdays${at}`;
    case "weekly": {
      const names = dayNames.filter((d) => r.days?.includes(d.key)).map((d) => d.short);
      if (names.length === 0) return `Weekly${at}`;
      const said = names.length === 1 ? names[0] : `${names.slice(0, -1).join(", ")} and ${names[names.length - 1]}`;
      return `Weekly on ${said}${at}`;
    }
    case "monthly":
      return `Monthly on the ${ordinal(r.day ?? 1)}${at}`;
    case "once": {
      const w = r.date ? wall(`${r.date}T00:00Z`) : null;
      return w ? `Once on ${w.day} ${months[w.month - 1]} ${w.year}${at}` : `Once${at}`;
    }
  }
}

/** When a task runs next, or the word for why it does not. */
export function nextSays(s: Pick<Schedule, "enabled" | "held" | "next" | "recurrence">, now = Date.now(), half = twelve): string {
  if (!s.enabled) return "Paused";
  if (s.held) return "Held";
  if (s.next) return clocked(capital(whenAt(s.next, now)), half);
  return s.recurrence.kind === "once" ? "Its time has passed" : "None";
}

/** The line under a run's day: how it went, when, how long it took and what it cost. */
export function runLine(r: ScheduleRun, half = twelve): string {
  return [
    pill(r).label,
    clocked(timeOf(runTime(r)), half),
    r.trigger === "now" ? "Run now" : "",
    took(r.began, r.ended),
    r.spent_micros > 0 ? dollars(r.spent_micros) : "",
  ]
    .filter((x) => x !== "")
    .join(" · ");
}

/** How long between two times: "48 s", "3 min", "1 h 5 min". */
export function took(from?: string, to?: string): string {
  if (!from || !to) return "";
  const ms = Date.parse(to) - Date.parse(from);
  if (!Number.isFinite(ms) || ms < 0) return "";
  const s = Math.round(ms / 1000);
  if (s < 60) return `${s} s`;
  const m = Math.round(s / 60);
  if (m < 60) return `${m} min`;
  return `${Math.floor(m / 60)} h ${m % 60} min`;
}

/** Millionths of a dollar as dollars: "$0.04", "$0.00". */
export function dollars(micros: number): string {
  const d = micros / 1e6;
  if (d > 0 && d < 0.01) return "under $0.01";
  return `$${d.toFixed(2)}`;
}

export type Tone = "ok" | "bad" | "warn" | "idle" | "busy";

/** A run is under way: starting, waiting, running, or paused by the switch that pauses every agent (P8-05). */
export function open(r: ScheduleRun): boolean {
  return r.status === "starting" || r.status === "queued" || r.status === "running" || r.status === "paused";
}

/** A run's state, as a pill: its words and its tone. */
export function pill(r: ScheduleRun): { label: string; tone: Tone } {
  if (r.waiting) return { label: "Waiting for you", tone: "warn" };
  switch (r.status) {
    case "starting":
      return r.error ? { label: "Waiting to start", tone: "warn" } : { label: "Starting", tone: "busy" };
    case "queued":
      return { label: "Starting", tone: "busy" };
    case "running":
      return { label: "Running", tone: "busy" };
    case "paused":
      return { label: "Paused", tone: "warn" };
    case "done":
      return r.late ? { label: "Done, late", tone: "warn" } : { label: "Done", tone: "ok" };
    case "stopped":
      return { label: "Stopped", tone: "idle" };
    case "gone":
      return { label: "Chat deleted", tone: "idle" };
    default:
      return { label: "Failed", tone: "bad" };
  }
}

/** The line under a run's pill that says why: late, waiting, or failed. */
export function why(r: ScheduleRun): string {
  const lines: string[] = [];
  if (r.trigger === "schedule" && r.late) {
    const at = timeOf(r.due);
    if (r.late_reason === "stopped") {
      lines.push(r.missed > 1
        ? `Missed ${r.missed} times, the last at ${at}, because Keystone was not running. Ran once when it was back.`
        : `Missed at ${at} because Keystone was not running. Ran once when it was back.`);
    } else {
      lines.push(r.missed > 1
        ? `Due at ${at}, ${r.missed} times while the run before was still going. Ran once when it ended.`
        : `Due at ${at}. It waited for the run before it, or for another background task to end.`);
    }
  }
  if (r.waiting) lines.push("A step waits for your approval, in its chat.");
  else if (r.error && (r.status === "failed" || r.status === "starting" || r.status === "stopped" || r.status === "gone")) lines.push(r.error);
  else if (open(r) && r.progress) lines.push(r.progress);
  return lines.join(" ");
}

/** How a schedule's last run went, for its row in the list. */
export function lastSaid(r: ScheduleRun | undefined, now = Date.now()): { label: string; tone: Tone } | null {
  if (!r) return null;
  const p = pill(r);
  if (open(r)) return p;
  return { label: `${p.label} ${dayOf(r.started, now)}`.trim(), tone: p.tone };
}

/** The time a run is listed under: when it was due, or when it was started by Run now. */
export function runTime(r: ScheduleRun): string {
  return r.trigger === "now" ? r.started : r.due;
}

/** A reason as a sentence of its own: a capital first and a full stop last. */
function sentence(words: string): string {
  const s = words.trim();
  if (s === "") return "";
  return capital(/[.!?]$/.test(s) ? s : `${s}.`);
}

/** What the strip under a task's head says when its latest run failed. */
export type FailedStrip = {
  says: string;
  /** Where the person signs Google in again, when that is what the run wants. Empty: the strip offers nothing; Run now is on the page. */
  reconnect: string;
};

/**
 * The strip under a task's head, from its latest run's own state and
 * reason: nothing unless that run failed. `google` is the app's path where
 * the person signs Google in again, given only while the server says
 * Google's sign-in is gone (googleReconnect); the strip offers it when the
 * run gave no reason of its own or its reason names Google. A run that
 * failed for anything else says its own reason.
 */
export function failedStrip(runs: readonly ScheduleRun[], google: string | null, now = Date.now()): FailedStrip | null {
  const r = runs[0];
  if (!r || r.waiting || r.status !== "failed") return null;
  const day = dayOf(runTime(r), now);
  let head = "The latest run failed.";
  if (day === "today" || day === "yesterday") head = `${capital(day)}'s run failed.`;
  else if (day !== "" && day !== "tomorrow") head = /\d/.test(day) ? `The run on ${day} failed.` : `${day}'s run failed.`;
  const reason = sentence(r.error ?? "");
  if (google && (reason === "" || /\b(google|gmail)\b/i.test(reason))) {
    return { says: `${head} Google needs you to sign in again.`, reconnect: google };
  }
  return { says: reason ? `${head} ${reason}` : head, reconnect: "" };
}

/** A banner at the top of the screen for a task whose latest run failed. */
export type FailedBanner = { id: string; name: string; says: string; reconnect: string };

/**
 * The banners at the top of the screen: one for each task whose latest run
 * failed, other than the chosen one, whose strip is under its own head. Each
 * names the task and says why in the strip's words ("Morning brief: today's
 * run failed. Google needs you to sign in again."), and offers Reconnect
 * Google on the strip's rule.
 */
export function failedBanners(
  list: readonly { id: string; name: string; last_run?: ScheduleRun }[],
  chosen: string,
  google: string | null,
  now = Date.now(),
): FailedBanner[] {
  const out: FailedBanner[] = [];
  for (const s of list) {
    if (s.id === chosen || !s.last_run) continue;
    const strip = failedStrip([s.last_run], google, now);
    if (!strip) continue;
    const says = /^(Today's|Yesterday's|The) /.test(strip.says) ? strip.says.charAt(0).toLowerCase() + strip.says.slice(1) : strip.says;
    out.push({ id: s.id, name: s.name, says: `${s.name}: ${says}`, reconnect: strip.reconnect });
  }
  return out;
}

/** The toast's words after one task is paused by its switch. */
export function pausedOne(name: string): string {
  return `${name} is paused. Nothing is lost.`;
}

/**
 * Where the person signs Google in again, when the server says its sign-in
 * no longer works: the path of the "Reconnect Google" button the new chat
 * screen is offered (GET /api/v1/suggestions, kind needs_you, P10-21).
 * Null when the server offers none. The screen asks nothing else about it.
 */
export function googleReconnect(
  list: readonly { kind: string; source: string; label: string; action: { type: string; to?: string } }[],
): string | null {
  for (const s of list) {
    if (s.kind === "needs_you" && s.source === "connector" && s.label === "Reconnect Google" && s.action.type === "open" && s.action.to) return s.action.to;
  }
  return null;
}

/**
 * The words on the toast and on the line that stays: scheduled runs are
 * held by the person's own switch.
 */
export const pausedWords = {
  pause: "Pause scheduled runs",
  resume: "Resume scheduled runs",
  toast: "Scheduled runs are paused. Nothing is lost.",
  line: "Scheduled runs are paused. No task starts a run until you resume them, and the times that pass meanwhile are not made up. A run under way goes on, and Run now still runs one.",
} as const;

/**
 * How long the toast stays, in milliseconds, from the setting
 * interface.scheduled_pause_toast already read as a time. Nothing, or a
 * time that did not read, is 0: no toast is shown, and the line that stays
 * says it at once, with its own way back.
 */
export function toastStays(ms: number | undefined): number {
  return ms !== undefined && Number.isFinite(ms) && ms > 0 ? ms : 0;
}

/** The zone as it reads in the middle of a sentence. */
export function zoneWords(z: { name?: string; label: string } | undefined): string {
  if (!z) return "your time zone";
  return z.name ? z.name : z.label.charAt(0).toLowerCase() + z.label.slice(1);
}

export const dayNames: { key: string; short: string }[] = [
  { key: "mon", short: "Mon" },
  { key: "tue", short: "Tue" },
  { key: "wed", short: "Wed" },
  { key: "thu", short: "Thu" },
  { key: "fri", short: "Fri" },
  { key: "sat", short: "Sat" },
  { key: "sun", short: "Sun" },
];

/**
 * Whether a model of the registry can run a scheduled task. An embedding
 * model and a decision model answer no chat (decision 0630), so the form
 * does not offer them, as the chat's model picker does not.
 */
export function runsTasks(capabilities: readonly string[] | undefined): boolean {
  return !(capabilities ?? []).some((c) => c === "embedding" || c === "decision");
}
