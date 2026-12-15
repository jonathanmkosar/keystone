// Signed-in sites and the sign-in view on the screen (P10-09): the events a
// person's keys, clicks and wheel become, where a click lands in the
// browser's pixels, the batches a poll carries, and the words. Run by Node's
// own test runner (`npm test` in web/app, decision 0501). Every name is
// invented.

import assert from "node:assert/strict";
import { test } from "node:test";
import { agoWords, clickEvent, idleWords, keptWords, keyEvent, maxEvents, pointAt, shotPath, siteLine, takeBatch, textEvents, wheelEvent, type InputEvent } from "../src/signInWords.ts";

test("text a phone's keyboard gives is one key a character, in order", () => {
  assert.deepEqual(textEvents("a@B"), [
    { type: "key", key: "a", code: "" },
    { type: "key", key: "@", code: "" },
    { type: "key", key: "B", code: "" },
  ]);
  assert.deepEqual(textEvents("x\n"), [
    { type: "key", key: "x", code: "" },
    { type: "key", key: "Enter", code: "Enter" },
  ]);
  assert.deepEqual(textEvents("\t"), [{ type: "key", key: "Tab", code: "Tab" }]);
  assert.deepEqual(textEvents("\u0007\u007f"), []);
  assert.deepEqual(textEvents("é😀"), [
    { type: "key", key: "é", code: "" },
    { type: "key", key: "😀", code: "" },
  ]);
  assert.deepEqual(textEvents(""), []);
});

test("a key is sent as the page reads it, and a modifier alone is not sent", () => {
  assert.deepEqual(keyEvent({ key: "a", code: "KeyA" }), { type: "key", key: "a", code: "KeyA" });
  assert.deepEqual(keyEvent({ key: "A", code: "KeyA", shiftKey: true }), { type: "key", key: "A", code: "KeyA", shift: true });
  assert.deepEqual(keyEvent({ key: "Enter", code: "Enter" }), { type: "key", key: "Enter", code: "Enter" });
  assert.equal(keyEvent({ key: "Shift", code: "ShiftLeft", shiftKey: true }), null);
  assert.equal(keyEvent({ key: "Control" }), null);
  assert.equal(keyEvent({ key: "F5" }), null);
  assert.equal(keyEvent({ key: "e", isComposing: true }), null);
  assert.deepEqual(keyEvent({ key: "é" }), { type: "key", key: "é", code: "" });
});

test("a click lands in the browser's own pixels, whatever size the screenshot is drawn", () => {
  const box = { left: 100, top: 50, width: 640, height: 400 };
  assert.deepEqual(pointAt(420, 250, box, 1280, 800), { x: 640, y: 400 });
  assert.deepEqual(clickEvent(100, 50, box, 1280, 800), { type: "click", x: 0, y: 0 });
  assert.equal(clickEvent(99, 50, box, 1280, 800), null);
  assert.equal(clickEvent(800, 50, box, 1280, 800), null);
  assert.deepEqual(wheelEvent(420, 250, 0, 100, box, 1280, 800), { type: "wheel", x: 640, y: 400, dx: 0, dy: 200 });
  assert.equal(pointAt(1, 1, { left: 0, top: 0, width: 0, height: 0 }, 1280, 800), null);
});

test("a poll's screenshot is read from Keystone's own address, by its number", () => {
  assert.equal(shotPath(7), "/api/v1/browser/signin/shots/7");
  assert.equal(shotPath(0), "");
  assert.equal(shotPath(undefined), "");
});

test("a poll carries at most the events the server takes, in order, and leaves the rest", () => {
  const queue: InputEvent[] = Array.from({ length: maxEvents + 3 }, (_, i) => ({ type: "key", key: String(i % 10) }));
  const first = takeBatch(queue);
  assert.equal(first.length, maxEvents);
  assert.equal(first[0].key, "0");
  assert.equal(queue.length, 3);
  assert.deepEqual(takeBatch(queue).length, 3);
  assert.deepEqual(takeBatch(queue), []);
});

test("a site's line says whether it is signed in and when it was last used", () => {
  const now = new Date("2026-11-28T12:00:00Z");
  const site = { id: "x", domain: "harbour.example", sensitive: false, added: "2026-11-28T08:00:00Z", signed_in: "", used: "" };
  assert.match(siteLine(site, now), /Not signed in yet/);
  assert.equal(siteLine({ ...site, signed_in: "2026-11-28T10:00:00Z" }, now), "Not used by the agent yet. Signed in 2 hours ago.");
  assert.equal(siteLine({ ...site, signed_in: "2026-11-26T12:00:00Z", used: "2026-11-28T11:59:30Z" }, now), "Last used just now. Signed in 2 days ago.");
  assert.equal(agoWords("", now), "");
  assert.equal(agoWords("2026-11-28T11:59:00Z", now), "a minute ago");
});

test("Done says what it kept by names only, and the idle close is told", () => {
  assert.match(keptWords({ site: "harbour.example", how: "done", kept: { "harbour.example": ["harbour_session"] } }), /keeps one cookie/);
  assert.match(keptWords({ site: "harbour.example", how: "done", kept: {} }), /Nothing of harbour.example was kept/);
  assert.equal(idleWords(undefined), "");
  assert.equal(idleWords(600_000), "");
  assert.equal(idleWords(45_000), "Closes in 45 seconds with nothing done.");
  assert.equal(idleWords(90_000), "Closes in 2 minutes with nothing done.");
});
