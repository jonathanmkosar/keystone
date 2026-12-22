import { test } from "node:test";
import assert from "node:assert/strict";
import { loadingTitle, loadingView, places, titleFor } from "../src/places.ts";
import { partOfDay } from "../src/composerSheet.ts";

test("the header names the page a path opens", () => {
  assert.equal(titleFor("/"), "New chat");
  assert.equal(titleFor("/settings"), "Settings");
  assert.equal(titleFor("/settings/models"), "Settings");
  assert.equal(titleFor("/projects/an-invented-project"), "Projects");
  assert.equal(titleFor("/memory/pages/p3"), "Memory");
  assert.equal(titleFor("/memory/new"), "Memory");
  assert.equal(titleFor("/skills/hooks"), "Skills");
  assert.equal(titleFor("/chats"), "Recents");
  for (const p of places) assert.equal(titleFor(p.to), p.label);
  assert.equal(titleFor("/nowhere"), "Keystone");
});

test("Operations has its own name in the header, and Agents keeps its row", () => {
  assert.equal(titleFor("/operations"), "Operations");
  assert.equal(titleFor("/agents"), "Agents");
  assert.equal(places.some((p) => p.to === "/agents"), true);
});

test("while the app loads, the new chat screen keeps its shape and every other page is bars", () => {
  assert.equal(loadingView("/"), "home");
  for (const path of ["/chats/abc", "/chats", "/settings", "/scheduled", "/nowhere"]) assert.equal(loadingView(path), "page");
});

test("while the app loads, an open chat has no title yet and every other page has its own", () => {
  assert.equal(loadingTitle("/chats/abc"), "");
  assert.equal(loadingTitle("/"), "New chat");
  assert.equal(loadingTitle("/chats"), "Recents");
  assert.equal(loadingTitle("/memory"), "Memory");
});

test("the day has three parts", () => {
  const at = (hour: number) => partOfDay(new Date(2026, 11, 3, hour, 30));
  assert.equal(at(0), "morning");
  assert.equal(at(11), "morning");
  assert.equal(at(12), "afternoon");
  assert.equal(at(17), "afternoon");
  assert.equal(at(18), "evening");
  assert.equal(at(23), "evening");
});
