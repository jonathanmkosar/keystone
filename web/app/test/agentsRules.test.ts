import { test } from "node:test";
import assert from "node:assert/strict";
import { isOpen, readAgainIn, rowsOf } from "../src/agentsRules.ts";

const task = (id: string, status: string, created: string, more = {}) => ({ id, title: id, scheduled: false, status, waiting: false, chat_id: "from", work_chat_id: `work-${id}`, created, ...more });

test("what waits is first, then what works, then what ended, each newest first", () => {
  const rows = rowsOf(
    [task("old", "done", "1", { progress: "Done." }), task("run", "running", "2", { scheduled: true, progress: "reading" }), task("ask", "running", "3", { waiting: true }), task("bad", "failed", "4", { error: "no answer", progress: "x" })],
    [{ id: "sub", title: "sub", status: "queued", waiting: false, progress: "", chat_id: "from", work_chat_id: "w", created: "5" }],
  );
  assert.deepEqual(rows.waiting.map((r) => r.id), ["ask"]);
  assert.deepEqual(rows.working.map((r) => [r.id, r.kind, r.line]), [["sub", "subagent", ""], ["run", "schedule", "reading"]]);
  assert.deepEqual(rows.ended.map((r) => [r.id, r.line, r.opens]), [["bad", "no answer", "work-bad"], ["old", "", "work-old"]]);
});

test("a paused one has not ended, and the list is read often only while something works", () => {
  assert.equal(isOpen({ status: "paused" }), true);
  assert.equal(isOpen({ status: "stopped" }), false);
  assert.ok(readAgainIn(true) < readAgainIn(false));
});
