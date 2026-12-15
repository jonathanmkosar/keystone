// A step that failed, in plain words, and what the person can do about it
// (decision 1014). Run by Node's own test runner (`npm test` in web/app).
// Every name in it is invented.

import assert from "node:assert/strict";
import { test } from "node:test";
import { connectorsPath, couldNot, failureReason, problemOf, readProblem, reconnectLabel, reconnects, reconnectSays, runAgainText, runFailed } from "../src/stepProblems.ts";

test("a problem is read from the event's code and connector, and from a message's list", () => {
  assert.deepEqual(readProblem("sign_in_gone", " Google "), { code: "sign_in_gone", connector: "Google" });
  assert.deepEqual(readProblem("unreachable", ""), { code: "unreachable" });
  assert.equal(readProblem("", "Google"), undefined);
  assert.equal(readProblem(7, "Google"), undefined);
  const list = [null, { id: "call_a", code: "unreachable", connector: "Harbour notes" }, { id: "call_b", code: "sign_in_gone", connector: "Google" }];
  assert.deepEqual(problemOf(list, "call_b"), { code: "sign_in_gone", connector: "Google" });
  assert.equal(problemOf(list, "call_c"), undefined);
  assert.equal(problemOf(undefined, "call_a"), undefined);
  assert.equal(problemOf(list, undefined), undefined);
});

test("a failed step says what could not be done", () => {
  assert.equal(couldNot("Read your calendar"), "Could not read your calendar");
  assert.equal(couldNot("Use notes_search"), "Could not use notes_search");
  assert.equal(couldNot("  "), "Could not finish a step");
});

test("why a step failed, in plain words", () => {
  assert.equal(failureReason("anything", { code: "sign_in_gone", connector: "Google" }), "Google needs a new sign-in");
  assert.equal(failureReason("anything", { code: "sign_in_gone" }), "The connector needs a new sign-in");
  assert.equal(failureReason("anything", { code: "unreachable", connector: "Harbour notes" }), "Harbour notes could not be reached");
  assert.equal(failureReason("anything", { code: "unreachable" }), "The connector could not be reached");
  assert.equal(failureReason("The tool ran for longer than 30 seconds and was stopped."), "took too long");
  assert.equal(failureReason("The tool broke while it ran."), "broke while it ran");
  assert.equal(failureReason("The tool ran, and its result could not be recorded."), "could not be recorded");
  // A server's own words never become a reason.
  assert.equal(failureReason("Google needs a new sign-in"), "failed");
  assert.equal(failureReason(undefined), "failed");
});

test("Reconnect is offered once for each connector whose sign-in was refused", () => {
  const google = { code: "sign_in_gone", connector: "Google" };
  const steps = [
    { failed: true, broke: true, problem: google },
    { failed: true, broke: true, problem: google },
    { failed: true, broke: true, problem: { code: "unreachable", connector: "Harbour notes" } },
    { failed: true, broke: true, problem: { code: "sign_in_gone", connector: "Harbour notes" } },
    { failed: false, problem: { code: "sign_in_gone", connector: "Lighthouse" } },
  ];
  assert.deepEqual(reconnects(steps), ["Google", "Harbour notes"]);
  assert.deepEqual(reconnects([{ failed: true, problem: { code: "sign_in_gone" } }]), [""]);
  assert.equal(reconnectLabel("Google"), "Reconnect Google");
  assert.equal(reconnectLabel(""), "Reconnect it");
  assert.match(reconnectSays("Google"), /The sign-in for Google no longer works/);
  assert.equal(connectorsPath, "/settings/connectors");
});

test("a run failed when a tool broke or the turn ended in an error", () => {
  assert.equal(runFailed([{ failed: true, broke: true }], false), true);
  assert.equal(runFailed([{ failed: true, broke: false }], false), false); // declined, stopped or not run
  assert.equal(runFailed([], true), true);
  assert.equal(runFailed([], false), false);
});

test("Run again sends the message the reply answered, as it was written", () => {
  assert.equal(runAgainText({ text: "Read my calendar and my mail.", files: 0 }), "Read my calendar and my mail.");
  assert.equal(runAgainText({ text: "Read this file.", files: 1 }), "");
  assert.equal(runAgainText({ text: "  ", files: 0 }), "");
  assert.equal(runAgainText(undefined), "");
});
