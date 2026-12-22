// How much a screen says (decision 1089): one short line, with the rest a
// tap away behind an i (Info.tsx). A tool's description is written for the
// model that calls it, and is never put on a screen whole, not even there:
// these cut it to a line for a row and to a sentence or two for the dialog.
//
// This file imports nothing, so Node's own test runner runs it as it is
// (decision 0501): web/app/test/briefWords.test.ts, which also holds every
// screen to longestNote.

/** The longest a fixed explanation on a screen may be, in letters. More goes behind an i. */
export const longestNote = 140;

/** A tool's row: about ten words. */
const rowLength = 80;
/** The dialog: a sentence or two. */
const dialogLength = 200;

/** The first paragraph of a description as plain words: no marks, no list of arguments. */
function plain(text: string): string {
  const paragraph = text.trim().split(/\n\s*\n|\n\s*(?:args|arguments|parameters|returns|usage|examples?|notes?)\s*:/i)[0] ?? "";
  return paragraph
    .replace(/<[^>]*>/g, " ")
    .replace(/\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/[`*#]+/g, "")
    .replace(/\s+/g, " ")
    .trim();
}

/** Cuts at a word, and says so. */
function cut(text: string, most: number): string {
  if (text.length <= most) return text;
  const at = text.lastIndexOf(" ", most - 1);
  return text.slice(0, at > most / 2 ? at : most - 1).replace(/[\s,;:.(–-]+$/, "") + "…";
}

function sentences(text: string): string[] {
  return text.match(/[\s\S]*?[.!?](?=\s|$)|[\s\S]+$/g)?.map((s) => s.trim()).filter((s) => s !== "") ?? [];
}

/** One line on what a tool does, for its row. */
export function shortLine(description: string): string {
  return cut(sentences(plain(description))[0] ?? "", rowLength);
}

/** A sentence or two on what a tool does, for the dialog behind its i. */
export function shortSummary(description: string): string {
  const [first = "", second = ""] = sentences(plain(description));
  const both = `${first} ${second}`.trim();
  return both.length <= dialogLength ? both : cut(first, dialogLength);
}
