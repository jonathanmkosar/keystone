// The approval card's answer for a task (P10-30): which cards offer it and
// what an answered card says. Run by Node's own test runner (`npm test` in
// web/app, decision 0501). Every name is invented.

import assert from "node:assert/strict";
import { test } from "node:test";
import { alwaysAnswer, alwaysAnswered, answeredTag, answeredWords, leaveTool, stillAsks, taskAnswer, thirdAnswer, waitingCards } from "../src/approvalWords.ts";

const words =
  "Skip the review: every tool of Harbour runs without asking in this chat for the next 30 minutes, whatever it does. What reaches other people you did not name, and what moves money, still asks.";

test("only a waiting card that carries the sentence is answered for the task", () => {
  const got = taskAnswer({
    tool: "harbour_add_berth",
    status: "pending",
    task_leave: words,
  });
  assert.equal(got?.label, "Skip the review");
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

// P10-31: the answer that is remembered for good.
const always =
  "Always: every tool of Harbour runs without asking from now on, in every chat. After a chat has read outside content, Keystone still checks each step against what you asked, and asks when it cannot tie one to it. What reaches other people you did not name, and what moves money, still asks. Take it back in Settings, Approvals.";

test("only a waiting card that carries the sentence is answered for good", () => {
  const got = alwaysAnswer({ tool: "harbour_add_berth", status: "pending", always });
  assert.equal(got?.label, "Always");
  assert.equal(got?.hint, always);
  assert.equal(alwaysAnswer({ tool: "harbour_add_berth", status: "pending" }), null);
  assert.equal(alwaysAnswer({ tool: "harbour_add_berth", status: "pending", always: " " }), null);
  assert.equal(alwaysAnswer({ tool: "harbour_add_berth", status: "approved", always }), null);
});

test("a card shows one remembered answer: Always when it carries it, else the task's", () => {
  const both = thirdAnswer({ tool: "harbour_add_berth", status: "pending", task_leave: words, always });
  assert.deepEqual(both, { how: "approve-always", label: "Always", hint: always });
  const task = thirdAnswer({ tool: "harbour_add_berth", status: "pending", task_leave: words });
  assert.deepEqual(task, { how: "approve-task", label: "Skip the review", hint: words });
  // A card for a call that reaches other people carries neither.
  assert.equal(thirdAnswer({ tool: "send_letter", status: "pending" }), null);
  assert.equal(thirdAnswer({ tool: "harbour_add_berth", status: "declined", task_leave: words, always }), null);
});

test("the words say what stays true after Always", () => {
  assert.match(alwaysAnswered, /^Approved\. It runs now/);
  for (const part of ["does not run on Always alone", "checks the step against what you asked", "reaches somebody you did not name asks", "moves money asks every time", "switched that check off"]) {
    assert.ok(stillAsks.join(" ").includes(part), part);
  }
});

test("only the cards that still wait are drawn, and an approved call's step says how it was answered", () => {
  const list = [
    { id: "a", tool: "harbour_add_berth", status: "approved" },
    { id: "b", tool: "harbour_move_ferry", status: "pending" },
    { id: "c", tool: "harbour_close_berth", status: "declined" },
    { id: "d", tool: "harbour_list_berths", status: "expired" },
  ];
  assert.deepEqual(
    waitingCards(list).map((a) => a.id),
    ["b"],
  );
  assert.deepEqual(waitingCards([]), []);

  assert.equal(answeredTag({ tool: "harbour_add_berth", status: "approved" }), "approved");
  assert.equal(answeredTag({ tool: "harbour_add_berth", status: "approved" }, "approve-task"), "approved, review skipped");
  assert.equal(answeredTag({ tool: "harbour_add_berth", status: "approved" }, "approve-always"), "always approved");
  assert.equal(answeredTag({ tool: leaveTool, status: "approved" }), "allowed");
  // A call that waits, or was not approved, wears no tag: its step says the rest.
  for (const status of ["pending", "declined", "expired", "stopped"]) {
    assert.equal(answeredTag({ tool: "harbour_add_berth", status }, "approve-always"), "");
  }
});
