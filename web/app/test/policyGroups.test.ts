// The Approvals screen's groups (decision 1083): Keystone's own tools
// first, then each connector's together, and one control for a group.

import assert from "node:assert/strict";
import { test } from "node:test";
import { allowAllTargets, choices, groupCounts, groupNote, groupPolicy, matches, policyGroups, shownPolicy, toChange } from "../src/policyGroups.ts";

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
    "Sets all 2 of its tools at once. Harbour runs without asking, in every chat, task and scheduled run.",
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

// P23-03: a tool the person has set nothing for runs when they ask for it.
test("a tool left alone shows that it runs when asked for, and one they set shows what they set", () => {
  const list = [
    { name: "save", policy: "ask", by_request: true, connector: "Harbour" },
    { name: "send", policy: "ask", by_request: true, overridden: true, connector: "Harbour" },
    { name: "read", policy: "always", connector: "Harbour" },
  ];
  assert.deepEqual(list.map(shownPolicy), ["request", "ask", "always"]);
  assert.equal(groupCounts(list), "1 always · 1 on request · 1 ask");
  assert.equal(groupCounts([list[0]!, list[2]!]), "1 always · 1 on request");
  assert.deepEqual(choices(list, ["always", "ask", "never"]), ["always", "request", "ask", "never"]);
  assert.deepEqual(choices([list[2]!], ["always", "ask", "never"]), ["always", "ask", "never"]);
  assert.deepEqual(toChange(list, "request").map((t) => t.name), ["send"], "only a tool that can have it, and has not");
  assert.deepEqual(toChange(list, "ask").map((t) => t.name), ["save", "read"]);
  assert.deepEqual(allowAllTargets(list).map((t) => t.name), ["save", "send"]);
  assert.match(groupNote("Harbour", 2, "request"), /runs what you ask for, and shows you a card for anything else/);
});
