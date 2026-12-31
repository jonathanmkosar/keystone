import assert from "node:assert/strict";
import { test } from "node:test";
import { changedLines, inOrder, standing, yesWords, type FixThing } from "../src/fixesWords.ts";

test("a skill's change is shown by its lines", () => {
  const got = changedLines("One\nTwo\nThree", "One\nTwo and a half\nThree\nFour").map((l) => `${l.is} ${l.text}`);
  assert.deepEqual(got, ["same One", "gone Two", "new Two and a half", "same Three", "new Four"]);
  assert.deepEqual(changedLines("", "One"), [{ text: "One", is: "new" }]);
});

test("what waits for a yes comes first and says so", () => {
  const t = (id: string, state: FixThing["state"], cause = "") => ({ id, state, cause }) as FixThing;
  assert.deepEqual(
    inOrder([t("a", "fixed"), t("b", "proposed"), t("c", "looked")]).map((x) => x.id),
    ["b", "a", "c"],
  );
  assert.equal(standing(t("b", "proposed")), "Waits for your yes");
  assert.equal(standing(t("c", "looked", "outside")), "Not Keystone");
  assert.equal(standing(t("c", "looked", "none")), "Nothing to change");
  assert.equal(yesWords({ skill: { name: "a", when: "b", instructions: "c" } }), "Keep the skill");
  assert.equal(yesWords({ setting: { key: "a", title: "b", value: "c", was: "d" } }), "Change the setting");
});
