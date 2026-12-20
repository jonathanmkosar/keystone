// What a chat has open (P10-15), and that a phone's sheets close with the
// chat's screen (P10-05).
import { test } from "node:test";
import assert from "node:assert/strict";
import { leaveSheets, openNow, setChatTools } from "../src/chatTools.ts";

test("leaving a chat on a phone closes its menu and its outline", () => {
  setChatTools("a", { outline: true });
  leaveSheets("a");
  assert.equal(openNow().outline, false, "the outline does not cover the chat when it is opened again");
  setChatTools("a", { menu: "more" });
  leaveSheets("a");
  assert.equal(openNow().menu, "");
});

test("leaving a chat keeps what is not a sheet, and what another chat has open", () => {
  setChatTools("a", { find: true, outline: true });
  leaveSheets("a");
  assert.equal(openNow().find, true, "the find bar stays as it was");
  setChatTools("b", { outline: true });
  leaveSheets("a");
  assert.deepEqual([openNow().chatId, openNow().outline], ["b", true]);
});
