// The words of the research card (P8-07): about how long, the budget, the
// head and the line under an answered card, the edited plan and why an
// answer was refused. Run by Node's own test runner (`npm test` in web/app,
// decision 0501).

import assert from "node:assert/strict";
import { test } from "node:test";
import { budgetWords, cardAfter, cardHead, cardProblem, minutesWords, planProblem, tidyPlan } from "../src/researchOfferWords.ts";

const plan = [
  { title: "Opening hours", task: "Find the days and hours the harbour museum is open this week." },
  { title: "What is on show", task: "Find what is on show at the harbour museum this month." },
];
const waiting = { state: "waiting" as const, offer: "card" as const, ready: false, minutes: 6 };

test("about how long, in words", () => {
  assert.equal(minutesWords(6), "About 6 minutes");
  assert.equal(minutesWords(1), "About a minute");
  assert.equal(minutesWords(60), "About an hour");
  assert.equal(minutesWords(90), "About 1.5 hours");
  assert.equal(minutesWords(0), "");
});

test("the budget, in words", () => {
  assert.equal(budgetWords(3_000_000), "Up to $3.00");
  assert.equal(budgetWords(250_000), "Up to $0.25");
  assert.match(budgetWords(0), /only local/);
});

test("the head says what the card asks, or where it stands", () => {
  assert.equal(cardHead(waiting, { status: "running", stage: "plan", plan: [] }), "Making a plan first");
  assert.equal(cardHead({ ...waiting, ready: true }, { status: "running", stage: "parts", plan }), "Research this?");
  assert.equal(cardHead({ ...waiting, state: "started" }, { status: "running", plan }), "Research started");
  assert.equal(cardHead({ ...waiting, state: "edited" }, { status: "running", plan }), "Research started with your parts");
  assert.equal(cardHead({ ...waiting, state: "answered" }, { status: "stopped", plan }), "Answered instead");
  assert.equal(cardHead(waiting, { status: "failed", plan: [], error: { code: "spend_cap", message: "The research stopped at its budget before it found anything." } }), "Research could not plan");
});

test("the line under an answered or failed card", () => {
  assert.match(cardAfter({ ...waiting, state: "answered" }, { status: "stopped", plan }), /other branch/);
  assert.equal(cardAfter({ ...waiting, state: "answered", offer: "action" }, { status: "stopped", plan }), "You kept the reply above.");
  assert.match(cardAfter(waiting, { status: "failed", plan: [], error: { code: "spend_cap", message: "It stopped at its budget." } }), /^It stopped at its budget\. You can still/);
  assert.equal(cardAfter({ ...waiting, ready: true }, { status: "running", plan }), "");
});

test("an edited plan is tidied as the server tidies it, and checked", () => {
  assert.deepEqual(tidyPlan([{ title: "  Mill   sites ", task: "" }, { title: "", task: "" }, { title: "", task: "Find where the tide mills of the north coast stood." }]), [
    { title: "Mill sites", task: "Mill sites" },
    { title: "Find where the tide mills of", task: "Find where the tide mills of the north coast stood." },
  ]);
  assert.equal(planProblem([{ title: " ", task: "" }], 4), "Give the plan at least one part.");
  assert.match(planProblem([...plan, ...plan, ...plan], 4), /at most 4 parts\. Remove 2/);
  assert.equal(planProblem(plan, 4), "");
});

test("why an answer was refused", () => {
  assert.match(cardProblem(undefined, undefined, true), /signed out/);
  assert.match(cardProblem("too_many_research", undefined, false), /at once/);
  assert.match(cardProblem("plan_not_ready", undefined, false), /still being made/);
  assert.match(cardProblem("answered", undefined, false), /already/);
  assert.equal(cardProblem("bad_request", "the plan has no parts", false), "It was refused: the plan has no parts.");
  assert.match(cardProblem(undefined, undefined, false), /did not reach Keystone/);
});

// P8-09: a card that extends the chat's report, and the action below a reply.
test("a card that extends a report says so", async () => {
  const { extendsWords, insteadWords } = await import("../src/researchOfferWords.ts");
  const extending = { ...waiting, extends: { title: "Harbour museum", parts: 2 } };
  const task = { status: "running", plan };
  assert.equal(cardHead(extending, task), "Making a plan first");
  assert.equal(cardHead({ ...extending, ready: true }, task), "Extend the report?");
  assert.equal(cardHead({ ...extending, state: "started" as const }, task), "Extending the report");
  assert.equal(cardHead({ ...extending, state: "edited" as const }, task), "Extending the report with your parts");
  assert.equal(cardHead({ ...extending, state: "answered" as const }, task), "Answered instead");
  assert.match(extendsWords(extending), /“Harbour museum”, as a new version/);
  assert.equal(extendsWords(waiting), "");
  assert.equal(insteadWords("extend").label, "Extend the report instead");
  assert.equal(insteadWords("research").label, "Research this instead");
  assert.equal(insteadWords(undefined).label, "Research this instead");
});
