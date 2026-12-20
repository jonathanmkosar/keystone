// The approval card's answer for a task (P10-30): which cards offer it and
// what an answered card says. Run by Node's own test runner (`npm test` in
// web/app, decision 0501). Every name is invented.

import assert from "node:assert/strict";
import { test } from "node:test";
import { answeredWords, leaveTool, taskAnswer } from "../src/approvalWords.ts";

const words =
  "For this task: every tool of Harbour runs without asking for 30 minutes in this chat, whatever it does. Anything that reaches other people still asks.";

test("only a waiting card that carries the sentence is answered for the task", () => {
  const got = taskAnswer({
    tool: "harbour_add_berth",
    status: "pending",
    task_leave: words,
  });
  assert.equal(got?.label, "For this task");
  assert.equal(got?.hint, words);
  assert.equal(
    taskAnswer({ tool: "harbour_add_berth", status: "pending" }),
    null,
  );
  assert.equal(
    taskAnswer({
      tool: "harbour_add_berth",
      status: "pending",
      task_leave: " ",
    }),
    null,
  );
  assert.equal(
    taskAnswer({
      tool: "harbour_add_berth",
      status: "approved",
      task_leave: words,
    }),
    null,
  );
});

test("an answered card says what became of it, and a leave says it was allowed", () => {
  assert.equal(
    answeredWords({ tool: "harbour_add_berth", status: "approved" }),
    "Approved. It runs now.",
  );
  assert.equal(
    answeredWords({ tool: "harbour_add_berth", status: "declined" }),
    "Declined. It was not run, and the model has been told.",
  );
  assert.equal(
    answeredWords({ tool: leaveTool, status: "approved" }),
    "Allowed. The steps it names run without asking for a while.",
  );
  assert.equal(
    answeredWords({ tool: leaveTool, status: "declined" }),
    "Declined. It was not run, and the model has been told.",
  );
  assert.equal(
    answeredWords({ tool: "harbour_add_berth", status: "odd" }),
    "odd",
  );
});
