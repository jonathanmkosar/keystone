import { test } from "node:test";
import assert from "node:assert/strict";
import { canChange, waitWords, withSteer, type Waiting } from "../src/steering.ts";

const one: Waiting = { id: "a1", turn_id: "t1", text: "Only the ferry.", how: "join", status: "waiting" };

test("a waiting message is shown once, and goes when the reply has read it", () => {
  const w = withSteer(withSteer([], one), { ...one, how: "stop" });
  assert.equal(w.length, 1);
  assert.equal(w[0].how, "stop");
  assert.deepEqual(withSteer(w, { ...one, status: "joined" }), []);
  assert.deepEqual(withSteer(w, { ...one, status: "removed" }), []);
  assert.deepEqual(withSteer(w, { ...one, status: "left" }), []);
  assert.equal(withSteer(w, { ...one, status: "sent" }).length, 1); // until the chat holds its turn
});

test("one line says what will happen to it", () => {
  assert.equal(waitWords(one), "Joins at the next step");
  assert.equal(waitWords({ ...one, how: "after" }), "Answered after this reply");
  assert.equal(waitWords({ ...one, how: "stop" }), "Stopping the reply first");
  assert.equal(waitWords({ ...one, status: "sent" }), "Answered next");
  assert.equal(waitWords({ ...one, id: "local-1" }), "Sending");
  assert.equal(waitWords({ ...one, problem: "Not sent." }), "Not sent.");
});

test("it can be sent now or taken back only while it waits", () => {
  assert.equal(canChange(one), true);
  assert.equal(canChange({ ...one, how: "stop" }), false);
  assert.equal(canChange({ ...one, status: "sent" }), false);
  assert.equal(canChange({ ...one, id: "local-1" }), false);
  assert.equal(canChange({ ...one, problem: "Not sent." }), false);
});
