import { test } from "node:test";
import assert from "node:assert/strict";
import { workLabel, type WorkEntry } from "../src/workBox.ts";

const search = (over: Partial<Extract<WorkEntry, { kind: "tool" }>> = {}): WorkEntry => ({
  kind: "tool",
  running: false,
  line: { running: "Searching the web for hedges", asked: "Search the web for hedges", done: "Searched the web for hedges" },
  ...over,
});

test("while the reply runs, the line is what is happening now", () => {
  assert.equal(workLabel([{ kind: "thinking", running: true }], true), "Thinking");
  assert.equal(workLabel([{ kind: "thinking", running: false, seconds: 3 }, search({ running: true })], true), "Searching the web for hedges");
  assert.equal(workLabel([search({ running: true, waiting: true })], true), "Search the web for hedges: waiting for you");
});

test("once done, a summary", () => {
  assert.equal(workLabel([{ kind: "thinking", running: false, seconds: 4.2 }], false), "Thought for 4 seconds");
  assert.equal(workLabel([{ kind: "thinking", running: false }], false), "Thought");
  assert.equal(workLabel([search()], false), "Searched the web for hedges");
  assert.equal(workLabel([{ kind: "thinking", running: false, seconds: 1 }, search()], false), "Thought for 1 second, searched the web for hedges");
  assert.equal(workLabel([{ kind: "thinking", running: false, seconds: 2 }, search(), search(), { kind: "thinking", running: false, seconds: 3 }], false), "Thought for 5 seconds, used 2 tools");
  assert.equal(workLabel([search(), search({ failed: true }), search()], false), "Used 3 tools (1 failed)");
  assert.equal(workLabel([search({ failed: true })], false), "Search the web for hedges");
});

test("a stopped reply's running step reads as done", () => {
  assert.equal(workLabel([{ kind: "thinking", running: true }], false), "Thought");
});

import { gatherWork } from "../src/workBox.ts";

const steps = (...names: string[]) => ({ kind: "steps", steps: names });
const text = (t: string) => ({ kind: "text", text: t });

test("a reply's work is one box, with the short lines said between steps", () => {
  const parts = [steps("think"), text("Let me check your location and today's weather."), steps("think again", "location", "weather"), text("It is 51 degrees.")];
  const g = gatherWork(parts, 280);
  assert.equal(g.at, 0);
  assert.deepEqual(g.rows, [
    { kind: "step", step: "think" },
    { kind: "said", text: "Let me check your location and today's weather." },
    { kind: "step", step: "think again" },
    { kind: "step", step: "location" },
    { kind: "step", step: "weather" },
  ]);
  assert.deepEqual([...g.inBox], [1]);
});

test("the answer is never taken into the box", () => {
  const long = "x".repeat(281);
  const two = "One paragraph.\n\nAnd another.";
  const parts = [text("Before any step."), steps("a"), text(long), steps("b"), text(two), steps("c"), text("After the last step.")];
  const g = gatherWork(parts, 280);
  assert.equal(g.at, 1);
  assert.deepEqual(g.rows.map((r) => (r.kind === "step" ? r.step : r.text)), ["a", "b", "c"]);
  assert.equal(g.inBox.size, 0);
  assert.equal(gatherWork([steps("a"), text("Short."), steps("b")], 0).inBox.size, 0);
});

test("other parts stay where they are, and a reply with no steps has no box", () => {
  const g = gatherWork([steps("a"), { kind: "note", text: "Connecting again." }, steps("b")], 280);
  assert.deepEqual(g.rows.map((r) => (r.kind === "step" ? r.step : r.text)), ["a", "b"]);
  assert.equal(g.inBox.size, 0);
  assert.deepEqual(gatherWork([text("Just an answer.")], 280), { at: -1, rows: [], inBox: new Set() });
  assert.equal(gatherWork([steps("only")], 280).at, 0);
});

test("a lone tool that failed outright heads the box with what could not be done (decision 1014)", () => {
  const failed = { running: "Reading your calendar", asked: "Read your calendar", done: "Read your calendar", failed: "Could not read your calendar" };
  assert.equal(workLabel([search({ failed: true, line: failed })], false), "Could not read your calendar");
  assert.equal(workLabel([{ kind: "thinking", running: false, seconds: 2 }, search({ failed: true, line: failed })], false), "Thought for 2 seconds, could not read your calendar");
});
