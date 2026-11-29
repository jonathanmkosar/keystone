import { test } from "node:test";
import assert from "node:assert/strict";
import { countWords, findIn, fold, holds, isFindKey, keep, step } from "../src/chatFind.ts";

const pieces = (text: string, m: { start: number; end: number }[]) => m.map((x) => text.slice(x.start, x.end));

test("a match ignores case and accents and is given in the text's own places", () => {
  const text = "The Café opens at eight. The cafe closes at CAFÉ time.";
  const found = findIn(text, "cafe");
  assert.equal(found.length, 3);
  assert.deepEqual(pieces(text, found), ["Café", "cafe", "CAFÉ"]);
  assert.deepEqual(pieces(text, findIn(text, "Été")), []);
  assert.deepEqual(pieces("Un été à Paris", findIn("Un été à Paris", "ete")), ["été"]);
});

test("a letter written as a letter and a mark is taken whole", () => {
  const text = "résumé and resume";
  assert.deepEqual(pieces(text, findIn(text, "résumé")), ["résumé", "resume"]);
});

test("matches run in order and do not overlap", () => {
  assert.deepEqual(findIn("aaaa", "aa"), [
    { start: 0, end: 2 },
    { start: 2, end: 4 },
  ]);
});

test("the query's ends are trimmed; an empty query finds nothing", () => {
  assert.deepEqual(pieces("garden plans", findIn("garden plans", "  plans ")), ["plans"]);
  assert.deepEqual(findIn("anything", ""), []);
  assert.deepEqual(findIn("anything", "   "), []);
  assert.deepEqual(findIn("", "a"), []);
});

test("words across the pieces a message is drawn in are found in the joined text", () => {
  // FindBar joins the text nodes of a message: "**bold** word" is drawn as two pieces.
  const joined = ["Plant the ", "tomatoes", " in May"].join("");
  assert.deepEqual(pieces(joined, findIn(joined, "the tomatoes in")), ["the tomatoes in"]);
});

test("folding keeps a map back to the original", () => {
  const { folded, from } = fold("Ça va");
  assert.equal(folded, "ca va");
  assert.equal(from.length, folded.length + 1);
  assert.equal(from[0], 0);
  assert.equal(from[folded.length], 5);
});

test("holds: case and accents ignored, an empty query is in every text", () => {
  assert.equal(holds("Winter Squash", "squash"), true);
  assert.equal(holds("Crème brûlée", "creme brulee"), true);
  assert.equal(holds("Winter Squash", "pumpkin"), false);
  assert.equal(holds("anything", ""), true);
});

test("stepping goes round at either end", () => {
  assert.equal(step(0, 3, 1), 1);
  assert.equal(step(2, 3, 1), 0);
  assert.equal(step(0, 3, -1), 2);
  assert.equal(step(1, 3, -1), 0);
  // From none yet: down is the first, up the last.
  assert.equal(step(-1, 3, 1), 0);
  assert.equal(step(-1, 3, -1), 2);
  // No matches: none.
  assert.equal(step(0, 0, 1), -1);
  assert.equal(step(4, 3, 1), 0);
});

test("a new count keeps the current match where it can", () => {
  assert.equal(keep(-1, 5), 0);
  assert.equal(keep(3, 5), 3);
  assert.equal(keep(7, 5), 4);
  assert.equal(keep(2, 0), -1);
});

test("the count's words", () => {
  assert.equal(countWords(-1, 0, ""), "");
  assert.equal(countWords(-1, 0, "  "), "");
  assert.equal(countWords(-1, 0, "kale"), "No matches");
  assert.equal(countWords(0, 12, "kale"), "1 of 12");
  assert.equal(countWords(2, 12, "kale"), "3 of 12");
  assert.equal(countWords(-1, 4, "kale"), "1 of 4");
});

test("Ctrl+F and Cmd+F open the bar; with Shift or Alt they are left alone", () => {
  const k = (over: Partial<Parameters<typeof isFindKey>[0]>) => isFindKey({ key: "f", ctrlKey: false, metaKey: false, shiftKey: false, altKey: false, ...over });
  assert.equal(k({ ctrlKey: true }), true);
  assert.equal(k({ metaKey: true }), true);
  assert.equal(k({ key: "F", ctrlKey: true }), true);
  assert.equal(k({}), false);
  assert.equal(k({ ctrlKey: true, shiftKey: true }), false);
  assert.equal(k({ ctrlKey: true, altKey: true }), false);
  assert.equal(k({ key: "g", ctrlKey: true }), false);
});
