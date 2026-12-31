// The Backups page's words (P13-06). Every value is invented.

import assert from "node:assert/strict";
import { test } from "node:test";
import { backupsFrom, howItStands, inTheFolder } from "../src/backupWords.ts";

test("it says what is missing, that it failed, or when it was made", () => {
  assert.match(howItStands(backupsFrom({})), /folder and make the key/);
  assert.match(howItStands(backupsFrom({ key_set: true })), /name a folder$/);
  assert.match(howItStands(backupsFrom({ folder: "/Volumes/Invented" })), /make the key$/);
  const on = { on: true, folder: "/Volumes/Invented", key_set: true };
  assert.match(howItStands(backupsFrom(on)), /within a minute/);
  assert.match(howItStands(backupsFrom({ ...on, made: "2026-03-04T03:00:00Z" })), /^On: last made /);
  assert.match(howItStands(backupsFrom({ ...on, running: true, problem: "x" })), /now$/);
  assert.match(howItStands(backupsFrom({ ...on, problem: "x" })), /failed$/);
});

test("a problem reads as a sentence, and sizes in plain units", () => {
  assert.equal(backupsFrom({ problem: "there is no such folder. Make it" }).problem, "There is no such folder. Make it.");
  assert.equal(inTheFolder(backupsFrom({ files: 1, bytes: 10 })), "1 file in the folder, 0.1 MB.");
  assert.equal(inTheFolder(backupsFrom({ files: 28, bytes: 3 * 1024 ** 3 })), "28 files in the folder, 3.0 GB.");
});
