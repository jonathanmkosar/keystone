// The approval card's answer for a task (P10-29): which cards offer it and
// what an answered card says. Run by Node's own test runner (`npm test` in
// web/app, decision 0501). Every name is invented.

import assert from "node:assert/strict";
import { test } from "node:test";
import { answeredWords, leaveTool, taskAnswer } from "../src/approvalWords.ts";

test("only a waiting card that carries a site is answered for the task", () => {
  const got = taskAnswer({ tool: "browser_click", status: "pending", leave_site: "harbour.example" });
  assert.equal(got?.label, "For this task");
  assert.match(got?.hint ?? "", /plain steps on harbour\.example run without asking/);
  assert.match(got?.hint ?? "", /Paying, buying, sending, posting and deleting still ask/);
  assert.equal(taskAnswer({ tool: "browser_click", status: "pending" }), null);
  assert.equal(taskAnswer({ tool: "browser_click", status: "pending", leave_site: " " }), null);
  assert.equal(taskAnswer({ tool: "browser_click", status: "approved", leave_site: "harbour.example" }), null);
});

test("an answered card says what became of it, and a leave says it was allowed", () => {
  assert.equal(answeredWords({ tool: "browser_click", status: "approved" }), "Approved. It runs now.");
  assert.equal(answeredWords({ tool: "browser_click", status: "declined" }), "Declined. It was not run, and the model has been told.");
  assert.equal(answeredWords({ tool: leaveTool, status: "approved" }), "Allowed. The steps it names run without asking for a while.");
  assert.equal(answeredWords({ tool: leaveTool, status: "declined" }), "Declined. It was not run, and the model has been told.");
  assert.equal(answeredWords({ tool: "browser_click", status: "odd" }), "odd");
});
