// The conversation outline (P10-15): a row for each message, narrowed by
// words from it. Plain functions with no browser and no React, so the tests
// can run them; Outline.tsx draws them. docs/architecture/web.md, "The
// chat's menu, find and outline".

import type { Item } from "./Conversation";
import type { Match } from "./chatFind";

export type OutlineEntry = {
  /** The item's key, which the drawn message carries as data-item. */
  key: string;
  who: "you" | "keystone";
  /** The message's text as it reads, without the marks of Markdown. */
  text: string;
  /** When it was written, as the server sent it; empty for a message not yet kept. */
  at: string;
};

/**
 * A message's text as it reads: headings, emphasis, code fences, quotes and
 * links' addresses taken off, and every run of spaces and lines made one
 * space.
 */
export function plain(text: string): string {
  return text
    .replace(/```[^\n]*\n?/g, " ")
    .replace(/!\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
    .replace(/^\s{0,3}(#{1,6}|>+|[-*+]|\d+[.)])\s+/gm, "")
    .replace(/(\*\*|\*|~~|`)(?=\S)([^\n]*?\S)\1/g, "$2")
    .replace(/(^|[^\w])(__|_)(?=\S)([^\n]*?\S)\2(?!\w)/g, "$1$3") // not the underscores inside a word
    .replace(/\s+/g, " ")
    .trim();
}

/** The outline's entries, oldest first: each message of the person and each reply that has words. */
export function outlineEntries(items: Item[]): OutlineEntry[] {
  const out: OutlineEntry[] = [];
  for (const item of items) {
    if (item.kind === "user") {
      const text = plain(item.text) || item.files.join(", ");
      if (text !== "") out.push({ key: item.key, who: "you", text, at: item.at ?? "" });
      continue;
    }
    const words = item.parts
      .filter((p) => p.kind === "text" || p.kind === "task")
      .map((p) => (p.kind === "text" || p.kind === "task" ? p.text : ""))
      .join("\n\n");
    const text = plain(words);
    if (text !== "") out.push({ key: item.key, who: "keystone", text, at: item.at ?? "" });
  }
  return out;
}

/**
 * The entries whose text passes the test, which is "holds the search box's
 * words" (chatFind.ts's holds, case and accents ignored). Each module stays
 * free of imports, so the tests run it as it is.
 */
export function narrow(entries: OutlineEntry[], test: (text: string) => boolean): OutlineEntry[] {
  return entries.filter((e) => test(e.text));
}

/**
 * The line an entry shows: its start, or with the first match of the words
 * searched for further on (chatFind.ts's findIn), the stretch around it, so
 * the row shows why it is there. The row's own style cuts it to one line.
 */
export function lineFor(text: string, first?: Match, room = 90): string {
  if (!first || first.end <= room) return text.length > room ? text.slice(0, room).trimEnd() + "…" : text;
  let from = Math.max(0, first.start - Math.floor(room / 3));
  const space = text.lastIndexOf(" ", from);
  if (space > 0 && first.start - space < room / 2) from = space + 1;
  const rest = text.slice(from, from + room).trimEnd();
  return "…" + rest + (from + room < text.length ? "…" : "");
}

/** The first letter of the person's first name, for their round mark; "?" when there is no name. */
export function letterOf(name: string): string {
  const first = name.trim().split(/\s+/)[0] ?? "";
  const letter = Array.from(first)[0];
  return letter ? letter.toLocaleUpperCase() : "?";
}

/**
 * When a message was written, as the outline says it: the time and the day,
 * "8:47 AM, Nov 23", with the year when it is not this year's. Empty for no
 * time or one that cannot be read.
 */
export function timeWords(at: string, now: Date = new Date(), locale?: string): string {
  if (!at) return "";
  const d = new Date(at);
  if (Number.isNaN(d.getTime())) return "";
  const time = d.toLocaleTimeString(locale, { hour: "numeric", minute: "2-digit" });
  const year = d.getFullYear() === now.getFullYear() ? undefined : "numeric";
  const day = d.toLocaleDateString(locale, { month: "short", day: "numeric", year });
  return `${time}, ${day}`;
}
