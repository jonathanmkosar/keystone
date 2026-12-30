// The calls of the Today page (P22-07, P22-09): the morning brief, and the
// goals and promises behind it. The routes are in
// docs/architecture/brief.md, and their shapes in docs/api/openapi.json.

import { ApiError, call } from "./api";

export type BriefKind = "today" | "overdue" | "due" | "news" | "ask" | "tomorrow" | "note" | "problem";
export type Tap = "done" | "dismissed" | "stopped" | "";

export type BriefItem = {
  kind: BriefKind;
  /** The event, the row of the list or the problem it is about. */
  ref: string;
  /** An event's time of day, HH:MM, or the day something is due. */
  at?: string;
  line: string;
  detail?: string;
  tap?: Tap;
  chat_id?: string;
  /** Opens the message it came from at Gmail. */
  link?: string;
  /** There was no room for it, or a model left it out. */
  left_out?: boolean;
  /** What "not again" may stop beside the thing itself. */
  can?: string[];
};

/** Mail or the calendar, and when it last answered. */
export type Source = { name: string; read?: string; failing?: boolean };

/** One message that is in no brief. */
export type LeftOut = { id: number; who: string; subject: string; at: string; why?: string; unsorted?: boolean; link: string };

export type DayBrief = { day: string; written: string; items: BriefItem[]; by_model?: boolean };
export type Today = { today: string; brief?: DayBrief; days: string[]; on: boolean; time: string; sources: Source[]; unsorted: number };
export type Stopped = { kind: string; ref: string; line: string; at: string; by_itself?: boolean };

export type StateItem = {
  id: string;
  kind: "goal" | "promise";
  words: string;
  who?: string;
  owes?: "me" | "them";
  due?: string;
  /** The words the day was worked out from, or that no day could be. */
  due_words?: string;
  status: "open" | "done" | "dropped";
  source: string;
  chat_id?: string;
  stated: boolean;
  confirmed: boolean;
  sensitive: boolean;
};

export type StateList = { today: string; open: StateItem[]; closed: StateItem[] };
export type StateNew = { kind: "goal" | "promise"; words: string; who?: string; owes?: "me" | "them"; due?: string };
export type StateChange = { words?: string; who?: string; owes?: "me" | "them"; due?: string; status?: "open" | "done" | "dropped"; confirmed?: boolean };

/** A list the server left empty may be null. */
const list = <T>(v: T[] | null | undefined): T[] => v ?? [];

function today(data: unknown): Today {
  const t = data as Today | undefined;
  if (!t || typeof t.today !== "string") throw new ApiError("not-ready", 200);
  return { ...t, days: list(t.days), sources: list(t.sources), unsorted: t.unsorted ?? 0, brief: t.brief && { ...t.brief, items: list(t.brief.items) } };
}

export async function getBrief(day = ""): Promise<Today> {
  return today(await call("GET", day ? `/api/v1/brief?day=${encodeURIComponent(day)}` : "/api/v1/brief"));
}

/** Writes today's brief now, or again. What was pressed stays. */
export async function writeBrief(): Promise<Today> {
  return today(await call("POST", "/api/v1/brief"));
}

export async function tapBrief(day: string, item: Pick<BriefItem, "kind" | "ref">, tap: Tap, what = ""): Promise<Today> {
  return today(await call("POST", "/api/v1/brief/tap", { day, kind: item.kind, ref: item.ref, tap, ...(what && { what }) }));
}

/** Opens a chat about one line, and says which. */
export async function askBrief(day: string, item: Pick<BriefItem, "kind" | "ref">): Promise<string> {
  return ((await call("POST", "/api/v1/brief/ask", { day, kind: item.kind, ref: item.ref })) as { chat_id: string }).chat_id;
}

/** The mail of the last days that is in no brief. */
export async function getLeft(): Promise<LeftOut[]> {
  return list(((await call("GET", "/api/v1/brief/left")) as { left?: LeftOut[] } | undefined)?.left);
}

/** Says a message belongs in the brief, and its sender's from now on. */
export async function wantLeft(id: number): Promise<Today> {
  return today(await call("POST", `/api/v1/brief/left/${id}/want`));
}

export type Verdict = "file" | "brief" | "today";

/** One sorted message for the person to judge. */
export type CheckItem = { id: number; who: string; subject: string; at: string; said: Verdict; words?: string; mark?: Verdict; link: string };

export type Check = {
  marked: number;
  right: number;
  belongs: number;
  filed: number;
  noise: number;
  through: number;
  needed: number;
  passes: boolean;
  messages: CheckItem[];
  use: { briefs: number; lines: number; done: number; dismissed: number; stopped: number; wanted: number };
};

function check(data: unknown): Check {
  const c = data as Check | undefined;
  if (!c || typeof c.needed !== "number") throw new ApiError("not-ready", 200);
  return { ...c, messages: list(c.messages) };
}

export async function getCheck(): Promise<Check> {
  return check(await call("GET", "/api/v1/brief/check"));
}

/** Says where a message belongs. Empty takes it back. */
export async function markCheck(id: number, verdict: Verdict | ""): Promise<Check> {
  return check(await call("POST", `/api/v1/brief/check/${id}`, { verdict }));
}

export async function clearCheck(): Promise<Check> {
  return check(await call("DELETE", "/api/v1/brief/check"));
}

export async function getStopped(): Promise<Stopped[]> {
  return list(((await call("GET", "/api/v1/brief/stopped")) as { stopped?: Stopped[] } | undefined)?.stopped);
}

export async function letBack(x: Pick<Stopped, "kind" | "ref">): Promise<void> {
  await call("DELETE", `/api/v1/brief/stopped/${encodeURIComponent(x.kind)}/${encodeURIComponent(x.ref)}`);
}

export async function getState(): Promise<StateList> {
  const s = (await call("GET", "/api/v1/state")) as StateList | undefined;
  if (!s || typeof s.today !== "string") throw new ApiError("not-ready", 200);
  return { ...s, open: list(s.open), closed: list(s.closed) };
}

export async function addState(item: StateNew): Promise<void> {
  await call("POST", "/api/v1/state", item);
}

export async function changeState(id: string, change: StateChange): Promise<void> {
  await call("PATCH", `/api/v1/state/${encodeURIComponent(id)}`, change);
}
