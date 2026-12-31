// What was done, and what is shown of it (P23-02). Every line is invented.
import { test } from "node:test";
import assert from "node:assert/strict";
import { byDay, dayOf, didWords, underReply, withThing, type Thing } from "../src/doneWords.ts";

const thing = (over: Partial<Thing>): Thing => ({ id: "a", chat_id: "c", chat_title: "Harbour", turn_id: "t1", tool: "x", did: "Added “Haul out”", times: 1, state: "can", says: "Takes it off.", tells: false, quiet: false, at: "2026-12-02T15:00:00Z", ...over });

test("a reply shows what it did in order, and not what a connector left unsaid", () => {
  const things = [thing({ id: "3" }), thing({ id: "2", quiet: true, state: "cannot" }), thing({ id: "1", turn_id: "t2" }), thing({ id: "0", state: "cannot" })];
  assert.deepEqual(underReply(things, "t1").map((t) => t.id), ["0", "3"]);
  assert.deepEqual(underReply(things, undefined), []);
});

test("a thing done often says so once", () => {
  assert.equal(didWords(thing({ did: "Use harbour_poke.", times: 12 })), "Use harbour_poke, 12 times");
  assert.equal(didWords(thing({})), "Added “Haul out”");
});

test("the list is by day, and one that is undone takes its place", () => {
  const noon = (day: number) => new Date(2026, 11, day, 12).toISOString();
  const things = [thing({ id: "c", at: noon(3) }), thing({ id: "b", at: noon(3) }), thing({ id: "a", at: noon(1) })];
  assert.deepEqual(byDay(things).map((d) => [d.day, d.things.length]), [["2026-12-03", 2], ["2026-12-01", 1]]);
  assert.equal(dayOf(noon(3)), "2026-12-03");
  assert.deepEqual(withThing(things, thing({ id: "b", state: "undone" })).map((t) => t.state), ["can", "undone", "can"]);
});
