import { test } from "node:test";
import assert from "node:assert/strict";
import { ownState, ownWords } from "../src/waymarksOwn.ts";

test("an answer that lacks a part reads as not there", () => {
  assert.deepEqual(ownState(null), { offered: false, using: false, open: "" });
  assert.deepEqual(ownState({ offered: true, using: "yes", open: 3 }), { offered: true, using: false, open: "" });
  assert.equal(ownState({ offered: true, using: true, open: "/waymarks/" }).open, "/waymarks/");
});

test("one that was just left is not opened, though it still runs", () => {
  assert.equal(ownState({ offered: true, using: false, open: "/waymarks/" }).open, "");
});

test("a person is told how it stands and what they can do", () => {
  assert.equal(ownWords({ offered: false, using: false, open: "" }).act, "admin");
  assert.equal(ownWords({ offered: true, using: false, open: "" }).act, "use");
  // One who uses it can leave, whether or not the admin still offers it.
  for (const offered of [true, false]) assert.deepEqual([ownWords({ offered, using: true, open: "/waymarks/" }).act, ownWords({ offered, using: true, open: "" }).pill], ["leave", "In use"]);
});
