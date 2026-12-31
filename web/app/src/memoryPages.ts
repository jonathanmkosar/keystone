// The Memory screen's rules that need no drawing (P6-09): which group a
// space is shown as and in what order, the words for when a page last
// changed, and what an import is said to have done. Tested in
// test/memoryPages.test.ts.

export type PageRow = { id: string; path: string; title: string; kind?: string; summary?: string; updated?: string };

export type SpaceRows = {
  name: string;
  sensitive: boolean;
  memories: { facts: string[]; added: string }[];
  pages: PageRow[];
  more_pages: number;
};

/** The spaces an export's own folders become, in the order they are shown, first. */
export const firstGroups = ["you", "topics", "areas", "people"] as const;

const groupNames: Record<string, string> = { you: "You", topics: "Topics", areas: "Areas", people: "People" };

/** A space's name as a heading: the four known groups by their names, any other space as it is. */
export function groupName(space: string): string {
  return groupNames[space] ?? space;
}

/** The spaces in the order they are shown: You, Topics, Areas, People, then the rest by name. */
export function inOrder<T extends { name: string }>(spaces: T[]): T[] {
  const rank = (name: string) => {
    const at = (firstGroups as readonly string[]).indexOf(name);
    return at < 0 ? firstGroups.length : at;
  };
  return [...spaces].sort((a, b) => rank(a.name) - rank(b.name) || a.name.localeCompare(b.name, undefined, { sensitivity: "base" }));
}

/** A group's pages by title. */
export function byTitle<T extends { title: string }>(pages: T[]): T[] {
  return [...pages].sort((a, b) => a.title.localeCompare(b.title, undefined, { sensitivity: "base", numeric: true }));
}

/** "Updated 4 months ago": when a page last changed, in a person's words. Empty when the store does not say. */
export function updatedWords(when: string | undefined, now: Date): string {
  if (!when) return "";
  const then = new Date(when).getTime();
  if (Number.isNaN(then)) return "";
  const minutes = Math.floor((now.getTime() - then) / 60000);
  const some = (n: number, one: string, many: string) => `Updated ${n === 1 ? one : `${n} ${many}`} ago`;
  if (minutes < 1) return "Updated just now";
  if (minutes < 60) return some(minutes, "a minute", "minutes");
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return some(hours, "an hour", "hours");
  const days = Math.floor(hours / 24);
  if (days < 2) return "Updated yesterday";
  if (days < 7) return `Updated ${days} days ago`;
  if (days < 14) return "Updated last week";
  if (days < 30) return `Updated ${Math.floor(days / 7)} weeks ago`;
  if (days < 60) return "Updated last month";
  if (days < 365) return `Updated ${Math.floor(days / 30)} months ago`;
  if (days < 730) return "Updated last year";
  return `Updated ${Math.floor(days / 365)} years ago`;
}

/** How many facts the memory pass kept in a space, and when the newest was added. */
export function factsOf(space: SpaceRows): { count: number; newest: string } {
  let count = 0;
  let newest = "";
  for (const m of space.memories) {
    count += m.facts.length;
    if (m.added > newest) newest = m.added;
  }
  return { count, newest };
}

/** A store read beside the one a person writes to (P28-03). */
export type AlsoRead = { adapter: string; pages: number; unavailable?: boolean };

/** What a knowledge store is called on a screen. */
export function storeName(adapter: string): string {
  if (adapter === "built-in") return "Keystone's built-in store";
  if (adapter === "waymarks") return "Waymarks";
  return adapter;
}

/** What else chats read, in a short line, or nothing. */
export function alsoWords(also: AlsoRead[] | undefined): string {
  return (also ?? []).map((a) => `Chats also read ${storeName(a.adapter)}${a.unavailable ? ", which does not answer just now" : a.pages > 0 ? `: ${pages(a.pages)}` : ""}.`).join(" ");
}

export type ImportDone = {
  added: number;
  changed: number;
  same: number;
  /** Pages newer here than in the copy, which stay (P28-01). */
  kept?: number;
  /** What was kept from chats, letters and mail that was new. */
  sources?: number;
  facts?: number;
  profile?: boolean;
  spaces: string[];
  skipped: { file: string; why: string }[];
};

function pages(n: number): string {
  return n === 1 ? "1 page" : `${n} pages`;
}

/** What an import did, in a sentence or two. */
export function importWords(d: ImportDone): string {
  const kept = d.kept ?? 0;
  const total = d.added + d.changed + d.same + kept;
  const parts: string[] = [];
  if (d.added > 0) parts.push(`${d.added} new`);
  if (d.changed > 0) parts.push(`${d.changed} changed`);
  if (d.same > 0) parts.push(`${d.same} already here as ${d.same === 1 ? "it is" : "they are"}`);
  if (kept > 0) parts.push(`${kept} newer here, and kept`);
  const more: string[] = [];
  if ((d.sources ?? 0) > 0) more.push(d.sources === 1 ? "1 memory" : `${d.sources} memories`);
  if (d.profile) more.push("your profile");
  let said = total === 0 ? (more.length > 0 ? `Brought in ${more.join(" and ")}.` : "Nothing was brought in.") : `Brought in ${pages(total)}: ${parts.join(", ")}.`;
  if (total > 0 && more.length > 0) said += ` Also ${more.join(" and ")}.`;
  if (d.skipped.length > 0) said += ` ${d.skipped.length === 1 ? "1 thing was" : `${d.skipped.length} things were`} skipped.`;
  return said;
}

/** The groups a new page can go in: the four known ones and every space there is, each once. */
export function groupChoices(spaces: { name: string }[]): string[] {
  const seen = new Set<string>(firstGroups);
  const rest = spaces.map((s) => s.name).filter((n) => !seen.has(n) && (seen.add(n), true));
  return [...firstGroups, ...rest.sort((a, b) => a.localeCompare(b, undefined, { sensitivity: "base" }))];
}

/** A group's name as a person typed it, made fit for a space: no slash, no space at either end. */
export function groupFrom(typed: string): string {
  const name = typed.replace(/[\\/]/g, " ").replace(/\s+/g, " ").trim();
  const known = Object.entries(groupNames).find(([, shown]) => shown.toLowerCase() === name.toLowerCase());
  return known ? known[0] : name;
}

/**
 * The settings the Memory screen shows as switches, in order (P6-12): what
 * is kept is used in chats, chats are remembered, and each chat is given a
 * recap so it is found again. They are the person's own settings, and
 * Settings shows the same ones.
 */
export const memorySwitchKeys = ["knowledge.recall", "knowledge.memory", "chats.recap"] as const;

export type SwitchRow = { key: string; title: string; summary: string; on: boolean };

type SwitchSetting = { key: string; title?: string; summary?: string; type: string; value: string; changeable: boolean };

/**
 * The switches as rows, in the screen's order. One the registry does not
 * have, that is not on-or-off, or that this person may not change is left
 * out, so a switch that is shown is one that works.
 */
export function memorySwitches(settings: SwitchSetting[]): SwitchRow[] {
  const rows: SwitchRow[] = [];
  for (const key of memorySwitchKeys) {
    const s = settings.find((one) => one.key === key);
    if (!s || s.type !== "bool" || !s.changeable) continue;
    rows.push({ key, title: s.title || key, summary: s.summary ?? "", on: s.value === "true" });
  }
  return rows;
}

type Words = { title: string; summary: string; body: string };

/**
 * What a rewrite altered, in a sentence: which of the title, the opening
 * line and the words. Empty when the page is as it was, so nothing is
 * offered to put back.
 */
export function revisedWords(was: Words, now: Words): string {
  const parts: string[] = [];
  if (was.title !== now.title) parts.push("the title");
  if (was.summary !== now.summary) parts.push("the opening line");
  if (was.body !== now.body) parts.push("the words");
  if (parts.length === 0) return "";
  const said = parts.length === 1 ? parts[0] : `${parts.slice(0, -1).join(", ")} and ${parts[parts.length - 1]}`;
  return `Keystone changed ${said}.`;
}

/**
 * Whether a group's rows are drawn: always for a normal group, and for a
 * sensitive one only once the person asked to see them.
 */
export function groupShown(sensitive: boolean, revealed: boolean): boolean {
  return !sensitive || revealed;
}

/** Whether there is a page to write out: an export of none is not offered. */
export function hasPages(spaces: { pages: unknown[]; more_pages: number }[]): boolean {
  return spaces.some((sp) => sp.pages.length > 0 || sp.more_pages > 0);
}

/** What is said when an export is saved: what the file is, and that it is the person's to keep safe. */
export const exportWords =
  "Saving every page as a zip of Markdown files. It holds your sensitive groups too and is not encrypted, so keep it where you keep private things.";
