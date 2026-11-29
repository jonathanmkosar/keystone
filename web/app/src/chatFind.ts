// Find in chat (P10-15): the matching and the stepping, with no browser and
// no React, so the tests can run them. FindBar.tsx walks the drawn messages,
// joins the text of the pieces each is drawn in, asks findIn for the matches
// and lights them. docs/architecture/web.md, "The chat's menu, find and
// outline".

/** A match, as the start and end of it in the text searched, end not included. */
export type Match = { start: number; end: number };

/**
 * A text with case and accents taken off, and for each of its characters the
 * place in the original it came from, so a match in the folded text can be
 * mapped back. "Été" folds to "ete"; "ß" stays one character.
 */
export function fold(text: string): { folded: string; from: number[] } {
  let folded = "";
  const from: number[] = [];
  let i = 0;
  for (const ch of text) {
    const plain = ch.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
    for (const c of plain) {
      folded += c;
      from.push(i);
    }
    i += ch.length;
  }
  from.push(text.length);
  return { folded, from };
}

/** The query as it is searched for: its ends trimmed, its case and accents off. */
export function foldQuery(query: string): string {
  return fold(query.trim()).folded;
}

/**
 * Every place the query is in the text, in order and not overlapping, in the
 * text's own positions. Case and accents are ignored. An empty query finds
 * nothing.
 */
export function findIn(text: string, query: string): Match[] {
  const q = foldQuery(query);
  if (q === "") return [];
  const { folded, from } = fold(text);
  const found: Match[] = [];
  let at = folded.indexOf(q);
  while (at >= 0) {
    const start = from[at];
    // The end is where the character after the match starts, so a letter
    // folded into two (or two into one) is taken whole.
    let end = from[at + q.length];
    if (end <= start) end = start + 1;
    found.push({ start, end });
    at = folded.indexOf(q, at + q.length);
  }
  return found;
}

/** True when the text holds the query, case and accents ignored. An empty query is in every text. */
export function holds(text: string, query: string): boolean {
  const q = foldQuery(query);
  return q === "" || fold(text).folded.includes(q);
}

/**
 * The match after (or before) the current one, going round at either end.
 * With no matches it is -1; from none yet (-1) the first step down is the
 * first match and the first step up is the last.
 */
export function step(current: number, total: number, by: 1 | -1): number {
  if (total <= 0) return -1;
  if (current < 0 || current >= total) return by === 1 ? 0 : total - 1;
  return (current + by + total) % total;
}

/** The current match kept across a new count: the same number while there is one, else the last. */
export function keep(current: number, total: number): number {
  if (total <= 0) return -1;
  if (current < 0) return 0;
  return Math.min(current, total - 1);
}

/** What the bar says of the matches: nothing before a query, then "3 of 12" or "No matches". */
export function countWords(current: number, total: number, query: string): string {
  if (foldQuery(query) === "") return "";
  if (total <= 0) return "No matches";
  return `${Math.max(0, current) + 1} of ${total}`;
}

/** The modifier key pressed with F opens the bar: Ctrl, or Cmd on a Mac. Shift or Alt with it are left alone. */
export function isFindKey(e: { key: string; ctrlKey: boolean; metaKey: boolean; shiftKey: boolean; altKey: boolean }): boolean {
  return (e.key === "f" || e.key === "F") && (e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey;
}
