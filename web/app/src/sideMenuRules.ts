// What the side menu and the Recents screen work out before they draw
// anything (P10-14): the first-name initial in the menu's foot, how many
// recent chats it lists, what is in Pinned and what is in Recents, the kind
// of each chat, the line under a title ("New · 14 minutes ago"), which chats
// are unread in this browser, the opening lines of a chat's last reply for
// its row menu, and the Recents screen's views; and, since decision 1015,
// which sub-agents' chats are tucked under the chat that started them and
// the count on the Agents row. docs/architecture/web.md describes it.
//
// This file imports nothing, so Node's own test runner runs it as it is
// (decision 0501): web/app/test/sideMenuRules.test.ts.

/** The setting that says how many recent chats the side menu lists. */
export const recentsKey = "interface.sidebar_recents";

/** Its default, as settings/interface.json says, used while it cannot be read. */
export const recentsDefault = 10;

/** The most the side menu lists, whatever the setting says. */
export const recentsMost = 50;

/**
 * The letter on the round button in the menu's foot: the first letter of the
 * first name. A name that starts with a mark, such as a quote, gives its
 * first letter or digit; a name with none gives its first character, and no
 * name gives "?".
 */
export function firstInitial(name: string): string {
  const first = name.trim().split(/\s+/)[0] ?? "";
  if (first === "") return "?";
  const letter = first.match(/[\p{L}\p{N}]/u)?.[0] ?? Array.from(first)[0];
  return letter.toLocaleUpperCase();
}

/**
 * How many recent chats the side menu lists, from the person's settings: a
 * whole number from 0 to 50. A value that does not read as a whole number
 * gives the default; one outside the range is brought into it.
 */
export function recentsLimit(settings: readonly { key: string; value: string }[]): number {
  const raw = settings.find((s) => s.key === recentsKey)?.value.trim() ?? "";
  if (!/^-?\d+$/.test(raw)) return recentsDefault;
  return Math.min(recentsMost, Math.max(0, Number(raw)));
}

/** The fields of a chat this file reads. api.ts's Chat has them. */
export type ListedChat = {
  id: string;
  title: string;
  starred: boolean;
  active: string;
  busy?: boolean;
  archived?: boolean;
  /** When the chat was made. */
  created?: string;
  /** The chat a sub-agent's own chat was started from (decision 1015). Absent on any other chat. */
  parent_chat_id?: string;
};

/** The fields of a project this file reads. api.ts's ProjectSummary has them. */
export type ListedProject = { id: string; name: string; archived?: boolean; pinned?: boolean };

/**
 * What the side menu's Pinned group holds: the pinned projects, then the
 * pinned chats in the list's order (the newest message first). An archived
 * chat or project is in neither.
 */
export function pinnedOf<C extends ListedChat, P extends ListedProject>(chats: readonly C[], projects: readonly P[]): { projects: P[]; chats: C[] } {
  return {
    projects: projects.filter((p) => p.pinned === true && p.archived !== true),
    chats: chats.filter((c) => c.starred && c.archived !== true),
  };
}

/**
 * What the side menu's Recents lists: the chats that are neither pinned nor
 * archived, the newest first, at most `limit` of them. `more` says there are
 * others, here or on the server, which View all shows.
 */
export function recentsOf<C extends ListedChat>(chats: readonly C[], limit: number, serverHasMore = false): { chats: C[]; more: boolean } {
  const all = chats.filter((c) => !c.starred && c.archived !== true);
  return { chats: all.slice(0, Math.max(0, limit)), more: serverHasMore || all.length > limit };
}

/**
 * The sub-agents' chats tucked under the chats that started them (decision
 * 1015, the owner's board "Side menu, sub-agents tucked under their chat").
 * `top` is the chats that are rows of their own, in the list's order, which
 * Pinned and Recents are then made from; `under` gives, for a chat that
 * started sub-agents, their chats, the one started first at the top.
 *
 * A sub-agent's chat goes under its parent when the parent is in the list
 * and neither is archived, pinned or not. It stays a row of its own when
 * its parent is not in the list (archived, deleted, or past what the server
 * lists), and when its parent is itself under another chat: the menu draws
 * one level, so nothing is ever hidden two folds down.
 */
export function tuckSubagents<C extends ListedChat>(chats: readonly C[]): { top: C[]; under: Map<string, C[]> } {
  const live = new Map<string, C>();
  for (const c of chats) if (c.archived !== true) live.set(c.id, c);
  const parentOf = (c: C): C | undefined => {
    if (c.archived === true || !c.parent_chat_id || c.parent_chat_id === c.id) return undefined;
    return live.get(c.parent_chat_id);
  };
  const top: C[] = [];
  const under = new Map<string, C[]>();
  for (const c of chats) {
    const parent = parentOf(c);
    if (!parent || parentOf(parent)) {
      top.push(c);
      continue;
    }
    const list = under.get(parent.id);
    if (list) list.push(c);
    else under.set(parent.id, [c]);
  }
  const made = (c: C) => Date.parse(c.created ?? "");
  for (const list of under.values()) {
    list.sort((a, b) => {
      const x = made(a);
      const y = made(b);
      return Number.isNaN(x) || Number.isNaN(y) ? 0 : x - y;
    });
  }
  return { top, under };
}

/** The chat whose sub-agents' chats hold this one, or undefined: the parent that opens itself while the chat is open. */
export function parentIn(under: ReadonlyMap<string, readonly { id: string }[]>, id: string | undefined): string | undefined {
  if (!id) return undefined;
  for (const [parent, list] of under) if (list.some((c) => c.id === id)) return parent;
  return undefined;
}

/** The open folds with one more open. The same set when it is open already, so nothing is drawn again. */
export function withOpen(open: ReadonlySet<string>, id: string): ReadonlySet<string> {
  return open.has(id) ? open : new Set([...open, id]);
}

/** The open folds with one turned over: opened when it was closed, closed when it was open. */
export function toggled(open: ReadonlySet<string>, id: string): ReadonlySet<string> {
  const next = new Set(open);
  if (!next.delete(id)) next.add(id);
  return next;
}

/** What the count button at a row's end says to a screen reader: "3 sub-agents in this chat". */
export function subagentsWords(n: number): string {
  return n === 1 ? "1 sub-agent in this chat" : `${n} sub-agents in this chat`;
}

/** What the server puts before a sub-agent's title when it names its chat (workTitlePrefix in internal/subagents/tool.go). */
export const subagentPrefix = "Sub-agent: ";

/**
 * A sub-agent chat's name under its parent: its title without the
 * "Sub-agent: " the server put before it, which the fold and the icon
 * already say. A title the person changed is shown as it is.
 */
export function tuckedTitle(title: string): string {
  if (!title.startsWith(subagentPrefix)) return title;
  return title.slice(subagentPrefix.length).trim() || title;
}

/**
 * How many of the person's agents are running now, for the Agents row: the
 * background tasks and scheduled runs with work under way and the
 * sub-agents that have not ended, as GET /api/v1/agents counts them. A
 * count that does not read as a whole number of 0 or more is none.
 */
export function runningCount(state: { working?: unknown; subagents?: unknown } | undefined): number {
  const whole = (v: unknown) => (typeof v === "number" && Number.isFinite(v) && v > 0 ? Math.floor(v) : 0);
  return whole(state?.working) + whole(state?.subagents);
}

/** The words at the end of the Agents row: "1 running", and nothing when nothing is. */
export function runningWords(n: number): string {
  return n > 0 ? `${n} running` : "";
}

/** What a chat is, for the small icon on its row. */
export type Kind = "chat" | "project" | "task" | "subagent";

/**
 * A chat's kind from what the chats table says of it: a background task's
 * or a scheduled run's chat, a sub-agent's, a chat in a project, or a plain
 * chat. A run is its run first, wherever it is filed.
 */
export function kindOf(row: { project?: unknown; task?: boolean; subagent?: boolean } | undefined): Kind {
  if (!row) return "chat";
  if (row.task === true) return "task";
  if (row.subagent === true) return "subagent";
  if (row.project) return "project";
  return "chat";
}

/** The icon each kind wears, by its name in Icon.tsx. */
export const kindIcon: Record<Kind, "chats" | "projects" | "scheduled" | "agents"> = {
  chat: "chats",
  project: "projects",
  task: "scheduled",
  subagent: "agents",
};

/** What each kind's icon says to a screen reader and on hover. */
export const kindWords: Record<Kind, string> = {
  chat: "Chat",
  project: "A chat in a project",
  task: "A background task or a scheduled run",
  subagent: "A sub-agent's chat",
};

const months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

function startOfDay(d: Date): number {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
}

/**
 * When something happened, as the Recents rows say it: "Just now",
 * "14 minutes ago", "3 hours ago" the same day, "Yesterday", "4 days ago"
 * within the week, then the date, with the year when it is not this one.
 * A time a little ahead of the clock reads as just now.
 */
export function ago(iso: string, now: Date = new Date()): string {
  const at = new Date(iso);
  if (Number.isNaN(at.getTime())) return "";
  const minutes = Math.floor((now.getTime() - at.getTime()) / 60000);
  if (minutes < 1) return "Just now";
  if (minutes < 60) return minutes === 1 ? "1 minute ago" : `${minutes} minutes ago`;
  const days = Math.round((startOfDay(now) - startOfDay(at)) / 86400000);
  if (days <= 0) {
    const hours = Math.floor(minutes / 60);
    return hours === 1 ? "1 hour ago" : `${hours} hours ago`;
  }
  if (days === 1) return "Yesterday";
  if (days < 7) return `${days} days ago`;
  const date = `${months[at.getMonth()]} ${at.getDate()}`;
  return at.getFullYear() === now.getFullYear() ? date : `${date}, ${at.getFullYear()}`;
}

/** The line under a title on the Recents screen: "New · 14 minutes ago" while it is unread. */
export function rowLine(active: string, unread: boolean, now: Date = new Date()): string {
  const when = ago(active, now);
  if (!unread) return when;
  return when ? `New · ${when}` : "New";
}

/** What this browser has seen of each chat: the time of its last message when it was last open. */
export type Seen = Record<string, string>;

/**
 * Whether a chat has a message this browser has not seen: its last message
 * is later than the one seen when it was last open or, for a chat never
 * opened here, later than `since`, the moment this browser started keeping
 * track. So nothing is lit the first time, and a reply that comes while the
 * chat is open is seen.
 */
export function isUnread(chat: { id: string; active: string }, seen: Seen, since: string): boolean {
  const active = Date.parse(chat.active);
  const was = Date.parse(seen[chat.id] ?? since);
  if (Number.isNaN(active) || Number.isNaN(was)) return false;
  return active > was;
}

/** Marks a chat seen up to `active`, keeping at most `most` chats, the ones seen last. */
export function markSeen(seen: Seen, id: string, active: string, most = 500): Seen {
  if (seen[id] === active) return seen;
  const next: Seen = { ...seen };
  delete next[id];
  next[id] = active;
  const ids = Object.keys(next);
  for (const old of ids.slice(0, Math.max(0, ids.length - most))) delete next[old];
  return next;
}

/** The fields of a message this file reads. api.ts's Message has them. */
export type ListedMessage = { role: string; blocks: readonly { type: string; text?: string }[] };

/**
 * The opening lines of a chat's last reply, for the card above its row menu:
 * its text with the marks of formatting taken out, on one line, cut at
 * `most` characters with an ellipsis. Empty when the chat has no reply with
 * text.
 */
export function openingLines(messages: readonly ListedMessage[], most = 180): string {
  for (let i = messages.length - 1; i >= 0; i--) {
    const m = messages[i];
    if (m.role !== "assistant") continue;
    const text = m.blocks
      .filter((b) => b.type === "text" && typeof b.text === "string")
      .map((b) => b.text)
      .join(" ");
    const plain = text
      .replace(/```[\s\S]*?```/g, " ")
      .replace(/!?\[([^\]]*)\]\([^)]*\)/g, "$1")
      .replace(/^\s{0,3}(#{1,6}|>|[-*+]|\d+\.)\s+/gm, "")
      .replace(/[*_`~]+/g, "")
      .replace(/\s+/g, " ")
      .trim();
    if (plain === "") continue;
    const chars = Array.from(plain);
    return chars.length > most ? chars.slice(0, most - 1).join("").trimEnd() + "…" : plain;
  }
  return "";
}

/** The Recents screen's views, chosen in its … menu. */
export const views = ["all", "pinned", "archived"] as const;
export type View = (typeof views)[number];

export const viewWords: Record<View, string> = { all: "All", pinned: "Pinned", archived: "Archived" };

/** The view a link names, or All. */
export function viewOf(param: string | null): View {
  return (views as readonly string[]).includes(param ?? "") ? (param as View) : "all";
}

/**
 * The chats table's filters for a view: the person's own filters with
 * Pinned's `starred` or Archived's `archived` added (P10-13's filter), and
 * neither for All. The table leaves archived chats out unless asked.
 */
export function viewFilters(view: View, filters: readonly string[]): string[] {
  const own = filters.filter((f) => f !== "archived" && (view !== "pinned" || f !== "starred"));
  if (view === "pinned") return [...own, "starred"];
  if (view === "archived") return [...own, "archived"];
  return own;
}
