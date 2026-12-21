// The Approvals screen's groups (decision 1083): Keystone's own tools
// first, then each connector's together, and one control for a group.

import assert from "node:assert/strict";
import { test } from "node:test";
import { groupNote, groupPolicy, policyGroups, toChange } from "../src/policyGroups.ts";

const tools = [
  { name: "berth_add", policy: "ask", connector: "Harbour" },
  { name: "allow_task", policy: "ask" },
  { name: "berth_list", policy: "always", connector: "Harbour" },
  { name: "atlas_find", policy: "always", connector: "Atlas" },
  { name: "read_page", policy: "always", connector: "" },
];

test("Keystone's own tools come first, then each connector by its label, in the tools' order", () => {
  const got = policyGroups(tools);
  assert.deepEqual(
    got.map((g) => [g.connector, g.tools.map((t) => t.name)]),
    [
      ["", ["allow_task", "read_page"]],
      ["Atlas", ["atlas_find"]],
      ["Harbour", ["berth_add", "berth_list"]],
    ],
  );
});

test("a group shows the policy every tool has, or mixed", () => {
  assert.equal(groupPolicy([{ name: "a", policy: "always" }, { name: "b", policy: "always" }]), "always");
  assert.equal(groupPolicy([{ name: "a", policy: "always" }, { name: "b", policy: "ask" }]), "mixed");
});

test("setting a group changes only the tools not on that policy already", () => {
  const harbour = policyGroups(tools)[2].tools;
  assert.deepEqual(
    toChange(harbour, "always").map((t) => t.name),
    ["berth_add"],
  );
  assert.deepEqual(toChange(harbour, "never").length, 2);
});

test("the line under a connector says what is set and that it holds everywhere", () => {
  assert.equal(
    groupNote("Harbour", 2, "always"),
    "Sets all 2 of its tools at once. Harbour runs without asking, in every chat, task and scheduled run. A tool it lists later starts at its default.",
  );
  assert.match(groupNote("Atlas", 1, "mixed"), /^Sets its one tool at once\. Its tools are set differently/);
  assert.match(groupNote("Atlas", 1, "ask"), /shows you a card first/);
});
