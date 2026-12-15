import { test } from "node:test";
import assert from "node:assert/strict";
import { findIn, holds } from "../src/chatFind.ts";
import { letterOf, lineFor, narrow, outlineEntries, plain, timeWords } from "../src/chatOutline.ts";
import type { Item } from "../src/Conversation.tsx";

const at = (h: number, m: number, day = 23) => new Date(2026, 10, day, h, m).toISOString();

const items: Item[] = [
  { kind: "user", key: "m1", text: "What should I plant in a shady bed?", files: [], id: 1, at: at(8, 47) },
  {
    kind: "reply",
    key: "r1",
    streaming: false,
    at: at(8, 48),
    parts: [
      { kind: "steps", steps: [{ kind: "thinking", text: "shade plants", running: false }] },
      { kind: "text", text: "## Shade lovers\n\n**Hostas** and *ferns* do well. Water the [ferns](https://example.test/ferns) weekly." },
    ],
  },
  { kind: "user", key: "m2", text: "", files: ["bed-plan.png"], id: 3, at: at(9, 2) },
  { kind: "reply", key: "r3", streaming: false, parts: [{ kind: "steps", steps: [] }] },
  { kind: "reply", key: "t9", streaming: false, at: at(9, 30), parts: [{ kind: "task", text: "The soil report is ready.", messageId: 9, chatId: "c1" }] },
  { kind: "user", key: "said", text: "And for a sunny one?", files: [] },
];

test("an entry for each message with words, oldest first, who wrote it and when", () => {
  const e = outlineEntries(items);
  assert.deepEqual(
    e.map((x) => [x.key, x.who]),
    [
      ["m1", "you"],
      ["r1", "keystone"],
      ["m2", "you"],
      ["t9", "keystone"],
      ["said", "you"],
    ],
  );
  assert.equal(e[0].at, at(8, 47));
  // A reply's words without Markdown's marks; its steps are not words.
  assert.equal(e[1].text, "Shade lovers Hostas and ferns do well. Water the ferns weekly.");
  // A message with only a file is named by the file.
  assert.equal(e[2].text, "bed-plan.png");
  // A message not kept yet has no time.
  assert.equal(e[4].at, "");
});

test("the search narrows the list, case and accents ignored", () => {
  const e = outlineEntries(items);
  const keys = (words: string) => narrow(e, (t) => holds(t, words)).map((x) => x.key);
  assert.deepEqual(keys(""), ["m1", "r1", "m2", "t9", "said"]);
  assert.deepEqual(keys("FERNS"), ["r1"]);
  assert.deepEqual(keys("sunny"), ["said"]);
  assert.deepEqual(keys("soil report"), ["t9"]);
  assert.deepEqual(keys("bed"), ["m1", "m2"]);
  assert.deepEqual(keys("cactus"), []);
  // The address behind a link is not words of the message.
  assert.deepEqual(keys("example.test"), []);
});

test("a row shows the start, or the stretch around a match further on", () => {
  const long = "Start with compost in the autumn. ".repeat(4) + "Then sow the wildflower seeds in early spring when the ground is soft.";
  assert.equal(lineFor("Short line"), "Short line");
  assert.ok(lineFor(long).startsWith("Start with compost"));
  assert.ok(lineFor(long).endsWith("…"));
  const around = lineFor(long, findIn(long, "wildflower")[0]);
  assert.ok(around.startsWith("…"), around);
  assert.ok(around.includes("wildflower"), around);
  // A match in the first stretch keeps the start.
  assert.ok(lineFor(long, findIn(long, "compost")[0]).startsWith("Start with compost"));
});

test("Markdown's marks are taken off", () => {
  assert.equal(plain("# Title\n\n- one\n- two\n\n> quoted `code` and __strong__"), "Title one two quoted code and strong");
  assert.equal(plain("```go\nfmt.Println(1)\n```"), "fmt.Println(1)");
  assert.equal(plain("snake_case_name stays"), "snake_case_name stays");
});

test("the person's letter is the first letter of their first name", () => {
  assert.equal(letterOf("Test Person One"), "T");
  assert.equal(letterOf("  élodie  Example "), "É");
  assert.equal(letterOf(""), "?");
  assert.equal(letterOf("   "), "?");
});

test("the time is the hour and the day, with the year when it is not this year's", () => {
  const now = new Date(2026, 10, 29, 12, 0);
  assert.equal(timeWords(at(8, 47), now, "en-US"), "8:47 AM, Nov 23");
  assert.equal(timeWords(new Date(2025, 0, 5, 15, 4).toISOString(), now, "en-US"), "3:04 PM, Jan 5, 2025");
  assert.equal(timeWords("", now, "en-US"), "");
  assert.equal(timeWords("not a time", now, "en-US"), "");
});
