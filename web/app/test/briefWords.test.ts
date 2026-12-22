// How much a screen says (decision 1089): a tool's description is cut to a
// line for its row and to a sentence or two behind its i, and no screen has
// a long explanation written out on it.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { longestNote, shortLine, shortSummary } from "../src/briefWords.ts";

const folder = fileURLToPath(new URL("../src/", import.meta.url));
const screens = readdirSync(folder).filter((f) => f.endsWith(".tsx"));
const read = (f: string) => readFileSync(folder + f, "utf8");

const dump = `Search the **harbour log** for entries. Matches words and tide times. Never returns a sealed entry.

Args:
    query (str): The words to look for, as a JSON string {"type": "string"}.
    limit (int): At most 50.`;

test("a tool's description is a line on its row and a sentence or two behind its i", () => {
  assert.equal(shortLine(dump), "Search the harbour log for entries.");
  assert.equal(shortSummary(dump), "Search the harbour log for entries. Matches words and tide times.");
  assert.equal(shortLine("Lists berths\nArgs: none"), "Lists berths");
  assert.equal(shortLine(""), "");
  assert.equal(shortSummary("  "), "");
});

test("a description that never ends its sentence is cut at a word", () => {
  const long = "finds " + "a berth by its number and its keeper ".repeat(40);
  for (const [said, most] of [[shortLine(long), 80], [shortSummary(long), 200]] as const) {
    assert.ok(said.length <= most, String(said.length));
    assert.match(said, /[a-z]…$/);
  }
  assert.ok(shortLine("x".repeat(500)).length <= 80);
});

test("no screen prints a description whole", () => {
  for (const f of screens) {
    assert.doesNotMatch(read(f).replace(/short(?:Line|Summary)\([^)]*\)/g, ""), /\{\s*\w+\.description\s*\}/, f);
  }
});

test("no screen has a long fixed explanation written out on it", () => {
  const found: string[] = [];
  for (const f of screens) {
    const s = read(f);
    const texts = [
      ...[...s.matchAll(/className="[^"]*\b(?:set-note|set-hint|quiet|[a-z-]*note)\b[^"]*"[^>]*>([^<]*)</g)].map((m) => m[1]),
      ...[...s.matchAll(/\b(?:note|short)="([^"]*)"/g)].map((m) => m[1]),
    ];
    for (const t of texts) {
      if (t.includes("`")) continue; // words worked out as the screen is drawn
      const plain = t.replace(/\{[^}]*\}/g, "").replace(/\s+/g, " ").trim();
      if (plain.length > longestNote) found.push(`${f}: ${plain}`);
    }
  }
  assert.deepEqual(found, [], "say it in one short line, and put the rest behind an i (Info.tsx)");
});
