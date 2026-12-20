// What the Memory screen says about Waymarks (decisions 1071 and 1072), and
// that the screen calls the two routes and forgets the token typed into it.
// Invented names only.

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { connectedWords, sentWords, waitingWords, type Connected, type MoveReport, type MoveState } from "../src/waymarksMove.ts";

const connected: Connected = { address: "http://127.0.0.1:7878", roles: [], jobs: [], store: { answers: true, pages: 1 }, adapter: "waymarks", switched: true };
const report: MoveReport = { sent: 0, sent_again: 0, already: 0, held: 0, failed: 0, left: 0, items: [], more: false };
const state = (waiting: number, changed: number, can = true): MoveState => ({ can, counts: { pages: 3, sources: 2, sent: 0, waiting, changed } });

test("connecting says where the memory is now", () => {
  assert.deepEqual(connectedWords(connected), {
    text: "Your memory is kept in your Waymarks at http://127.0.0.1:7878 now. Keystone can read 1 page there. The token you pasted was not kept.",
    problem: false,
  });
  const not = connectedWords({ ...connected, store: { answers: false, pages: 0, problem: "Waymarks did not answer Keystone's reader." }, adapter: "built-in", switched: false });
  assert.deepEqual(not, { text: "Waymarks was not connected. Waymarks did not answer Keystone's reader. Your memory is kept where it was.", problem: true });
  assert.match(connectedWords({ ...connected, store: { answers: false, pages: 0 } }).text, /cannot be read until this is put right/);
});

test("what waits to be sent is said, and nothing when nothing does", () => {
  assert.equal(waitingWords(undefined), "");
  assert.equal(waitingWords(state(5, 0, false)), "");
  assert.equal(waitingWords(state(5, 0)), "Keystone's own memory holds 5 pages and notes that are not in your Waymarks.");
  assert.equal(waitingWords(state(1, 1)), "Keystone's own memory holds 1 page or note that is not in your Waymarks. 1 has changed since it was sent.");
  assert.equal(waitingWords(state(0, 2)), "2 have changed since they were sent.");
});

test("a send says what went and what did not", () => {
  assert.deepEqual(sentWords(report), { text: "There was nothing to send.", problem: false });
  const some = sentWords({ ...report, sent: 3, already: 1, held: 2 });
  assert.equal(some.text, "3 went to your Waymarks. 1 was there already. 2 were held back. They are there as sources, and can be found. Waymarks' compile job files them into pages.");
  assert.equal(some.problem, false);
  const bad = sentWords({ ...report, sent_again: 1, failed: 1, left: 4, more: true });
  assert.match(bad.text, /^1 had changed and went again\. 1 failed\. 4 were not tried\. There is more to send: send again\./);
  assert.equal(bad.problem, true);
});

test("the Memory screen shows it, and clears the token before the call goes out", () => {
  const memory = readFileSync(new URL("../src/Memory.tsx", import.meta.url), "utf8");
  assert.match(memory, /<MemoryWaymarks adapter=\{m\.store\.adapter\}/);
  const part = readFileSync(new URL("../src/MemoryWaymarks.tsx", import.meta.url), "utf8");
  assert.match(part, /type="password" autoComplete="off"/);
  assert.ok(part.indexOf('setToken("");') < part.indexOf("`${base}/connect`"));
  assert.match(part, /call\("POST", `\$\{base\}\/move`\)/);
  assert.doesNotMatch(part, /localStorage|sessionStorage|console\./);
});
