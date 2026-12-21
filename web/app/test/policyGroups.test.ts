// The Approvals screen's groups (decision 1083): Keystone's own tools
// first, then each connector's together, and one control for a group.

import assert from "node:assert/strict";
import { test } from "node:test";
import { allowAllTargets, groupCounts, groupNote, groupPolicy, matches, policyGroups, toChange } from "../src/policyGroups.ts";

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

test("the search finds a tool by any of its words, its name with spaces, or its connector", () => {
  const t = { name: "browser_get_text", policy: "ask", connector: "Browser", description: "Returns the page as text.", label: "Read a page" };
  assert.ok(matches(t, "get text"));
  assert.ok(matches(t, "BROWSER page"));
  assert.ok(matches(t, "read a"));
  assert.ok(matches(t, ""));
  assert.ok(!matches(t, "calendar"));
});

test("Allow all and a group's Always pass over a tool that may not be always", () => {
  const list = [
    { name: "allow_task", policy: "ask", no_always: true },
    { name: "web_search", policy: "ask" },
    { name: "current_time", policy: "always" },
    { name: "browser_click", policy: "never", connector: "Browser" },
  ];
  assert.deepEqual(allowAllTargets(list).map((t) => t.name), ["web_search", "browser_click"]);
  assert.deepEqual(toChange(list, "always").map((t) => t.name), ["web_search", "browser_click"]);
  assert.deepEqual(toChange(list, "ask").map((t) => t.name), ["current_time", "browser_click"]);
});

test("a group's counts say how many tools are on each policy", () => {
  assert.equal(groupCounts([{ name: "a", policy: "always" }, { name: "b", policy: "ask" }, { name: "c", policy: "always" }]), "2 always · 1 ask");
  assert.equal(groupCounts([{ name: "a", policy: "never" }]), "0 always · 0 ask · 1 never");
});
