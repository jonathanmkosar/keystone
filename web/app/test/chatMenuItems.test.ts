import { test } from "node:test";
import assert from "node:assert/strict";
import { chatMenuItems, debugFileQuestion, debugFileURL, type ChatMenuState } from "../src/chatMenuItems.ts";

const state = (over: Partial<ChatMenuState> = {}): ChatMenuState => ({ incognito: false, archived: false, pinned: false, inProject: false, busy: false, ...over });
const labels = (s: ChatMenuState) => chatMenuItems(s).map((i) => i.label);
const item = (s: ChatMenuState, id: string) => chatMenuItems(s).find((i) => i.id === id);

test("an ordinary chat has every row, in the spec's order", () => {
  assert.deepEqual(labels(state()), ["New chat", "Pin", "Find in chat", "Conversation outline", "Share", "Rename", "Hand off", "Add to project", "Archive", "Debug file", "Delete"]);
});

test("Delete is the last row, in the error colour; no other row is", () => {
  const rows = chatMenuItems(state());
  assert.equal(rows.at(-1)?.id, "delete");
  assert.deepEqual(
    rows.filter((r) => r.danger).map((r) => r.id),
    ["delete"],
  );
});

test("a pinned chat offers Unpin", () => {
  assert.equal(item(state({ pinned: true }), "pin")?.label, "Unpin");
});

test("a chat in a project offers Move", () => {
  assert.deepEqual(labels(state({ inProject: true })), ["New chat", "Pin", "Find in chat", "Conversation outline", "Share", "Rename", "Hand off", "Move", "Archive", "Debug file", "Delete"]);
});

test("an archived chat offers Unarchive, and keeps its pin", () => {
  assert.deepEqual(labels(state({ archived: true, pinned: true })), ["New chat", "Unpin", "Find in chat", "Conversation outline", "Share", "Rename", "Hand off", "Add to project", "Unarchive", "Debug file", "Delete"]);
});

test("an incognito chat offers nothing that keeps it", () => {
  assert.deepEqual(labels(state({ incognito: true })), ["New chat", "Find in chat", "Conversation outline", "Rename", "Delete"]);
  // Whatever else its flags say.
  assert.deepEqual(labels(state({ incognito: true, pinned: true, archived: true, inProject: true })), ["New chat", "Find in chat", "Conversation outline", "Rename", "Delete"]);
});

test("a running turn holds Hand off back, and only Hand off", () => {
  const rows = chatMenuItems(state({ busy: true }));
  assert.deepEqual(
    rows.filter((r) => r.disabled).map((r) => r.id),
    ["handoff"],
  );
  assert.equal(item(state(), "handoff")?.disabled, false);
});

test("every row has an icon and Star is not a word of the menu", () => {
  for (const s of [state(), state({ pinned: true }), state({ archived: true }), state({ incognito: true })]) {
    for (const r of chatMenuItems(s)) {
      assert.ok(r.icon, r.id);
      assert.ok(!/star/i.test(r.label + (r.title ?? "")), r.label);
    }
  }
});

test("Debug file sits above Delete, says what the file holds, and an incognito chat has none", () => {
  const rows = chatMenuItems(state()).map((r) => r.id);
  assert.equal(rows.indexOf("debug"), rows.indexOf("delete") - 1);
  assert.equal(item(state({ incognito: true }), "debug"), undefined);
  for (const said of ["every message", "what tools read", "what each model was sent", "Keys and tokens are taken out", "someone you trust"]) {
    assert.ok(debugFileQuestion.includes(said), said);
  }
  assert.equal(debugFileURL("abc 123"), "/api/v1/chats/abc%20123/debug");
});
