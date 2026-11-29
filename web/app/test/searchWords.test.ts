// Web search providers on the screen (P7-08): a state's words and pill,
// the next reset or test, what is left of a quota, the record line that
// says who answered a search, and moving a provider in its order. Run by
// Node's own test runner (`npm test` in web/app, decision 0501).

import assert from "node:assert/strict";
import { test } from "node:test";
import { answeredBy, answeredWords, dollarsOf, leftWords, moved, needsAttention, nextWords, searchStateWords, wholeOf } from "../src/searchWords.ts";

test("each state has words and a tone, and a provider switched off reads as off", () => {
  assert.deepEqual(searchStateWords("ready"), { text: "Ready", tone: "ok" });
  assert.deepEqual(searchStateWords("out"), { text: "Out of quota", tone: "warn" });
  assert.deepEqual(searchStateWords("refused"), { text: "Key refused", tone: "bad" });
  assert.deepEqual(searchStateWords("failing"), { text: "Failing", tone: "bad" });
  assert.deepEqual(searchStateWords("ready", false), { text: "Off", tone: "idle" });
  assert.equal(searchStateWords("something new").text, "Not known");
});

test("only a provider out of quota or refusing its key links to its settings", () => {
  assert.equal(needsAttention("out"), true);
  assert.equal(needsAttention("refused"), true);
  assert.equal(needsAttention("cooling"), false);
  assert.equal(needsAttention("ready"), false);
  assert.equal(needsAttention("refused", false), false);
});

test("the next reset or test", () => {
  const now = Date.parse("2026-11-29T10:00:00Z");
  assert.equal(nextWords("ready", undefined, undefined, now), "");
  assert.equal(nextWords("refused", undefined, undefined, now), "until its key is changed");
  assert.equal(nextWords("cooling", "2026-11-29T10:00:20Z", undefined, now), "back in under a minute");
  assert.equal(nextWords("out", "2026-11-29T12:00:00Z", "2026-11-29T10:30:00Z", now), "tested in 30 minutes");
  assert.equal(nextWords("out", "2026-11-29T10:30:00Z", "2026-11-29T12:00:00Z", now), "resets in 30 minutes");
  assert.equal(nextWords("failing", undefined, "2026-11-29T15:00:00Z", now), "tested in about 5 hours");
  assert.equal(nextWords("failing", undefined, "2026-11-29T09:00:00Z", now), "tested at the next search");
  assert.equal(nextWords("out", undefined, undefined, now), "when is not known");
  assert.equal(nextWords("out", "0001-01-01T00:00:00Z", undefined, now), "when is not known");
});

test("what is left of a quota", () => {
  assert.equal(leftWords(41, "provider", 1000), "41 of 1000, as the provider says");
  assert.equal(leftWords(7, "count"), "7, by Keystone's count");
  assert.equal(leftWords(undefined, undefined, 500), "of 500, not known");
  assert.equal(leftWords(undefined, undefined), "not known");
});

test("dollars from millionths", () => {
  assert.equal(dollarsOf(0), "$0");
  assert.equal(dollarsOf(5000), "under $0.01");
  assert.equal(dollarsOf(125000), "$0.13");
});

test("the record line says who answered, and the step row names it only when it was not the first tried", () => {
  const first = "[1] Harbour tides\nhttps://tides.example\nHigh water at noon.\n\nAnswered by tavily.";
  const later = "[1] Harbour tides\nhttps://tides.example\nHigh water at noon.\n\nAnswered by brave, after tavily (out of quota), exa (key refused).\n";
  assert.deepEqual(answeredBy(first), { by: "tavily", after: [] });
  assert.deepEqual(answeredBy(later), {
    by: "brave",
    after: [
      { name: "tavily", why: "out of quota" },
      { name: "exa", why: "key refused" },
    ],
  });
  assert.equal(answeredWords(first), "");
  assert.equal(answeredWords(later), "from brave, after tavily (out of quota), exa (key refused)");
  assert.equal(answeredWords("Answered by Brave."), "");
  assert.equal(answeredWords("No results.\nAnswered by brave, after a thing."), "");
  assert.equal(answeredWords(undefined), "");
  assert.equal(answeredWords("Answered by brave, after tavily (out of quota).\r\n"), "from brave, after tavily (out of quota)");
});

test("moving a provider in its order", () => {
  assert.deepEqual(moved(["a", "b", "c"], "b", -1), ["b", "a", "c"]);
  assert.deepEqual(moved(["a", "b", "c"], "b", 1), ["a", "c", "b"]);
  const list = ["a", "b"];
  assert.equal(moved(list, "a", -1), list);
  assert.equal(moved(list, "z", 1), list);
});

test("a number typed in a field", () => {
  assert.equal(wholeOf("12"), 12);
  assert.equal(wholeOf("12.7"), 12);
  assert.equal(wholeOf(""), 0);
  assert.equal(wholeOf("-3"), 0);
  assert.equal(wholeOf("many"), 0);
});
