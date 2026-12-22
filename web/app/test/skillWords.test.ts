import { test } from "node:test";
import assert from "node:assert/strict";
import { hookUse, isSkillFile, skillUse, wordsOf } from "../src/skillWords.ts";

const now = Date.parse("2026-12-22T12:00:00Z");

test("a skill says how often it was used, and when last", () => {
  assert.equal(skillUse({ loads: 0 }, now), "Not used yet");
  assert.equal(skillUse({ loads: 1, last_loaded: "2026-12-22T11:55:00Z" }, now), "Used once, last 5 min ago");
  assert.equal(skillUse({ loads: 1204, last_loaded: "2026-12-19T12:00:00Z" }, now), "Used 1,204 times, last 3 days ago");
});

test("a hook says what it did last", () => {
  assert.equal(hookUse({ runs: 0 }, now), "Nothing yet");
  assert.equal(hookUse({ runs: 1, last: { did: "stop", tool: "gmail_send", chat_id: "c", at: "2026-12-22T10:00:00Z" } }, now), "Stopped gmail_send 2 h ago");
  assert.equal(hookUse({ runs: 3, last: { did: "note", tool: "web_fetch", chat_id: "c", at: "2026-12-22T12:00:00Z" } }, now), "Noted web_fetch just now, 3 in all");
});

test("words are one on a line or with commas", () => {
  assert.deepEqual(wordsOf(" harbour@example.test, tide table\n\n ferry "), ["harbour@example.test", "tide table", "ferry"]);
  assert.deepEqual(wordsOf(" "), []);
});

test("a pasted SKILL.md is known", () => {
  assert.equal(isSkillFile("---\nname: tides\ndescription: d\n---\nLook it up."), true);
  assert.equal(isSkillFile("Look it up.\n---\nThen go."), false);
});
