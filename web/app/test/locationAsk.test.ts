// Location when the agent needs it (P10-08): the pure part of the page's
// side of get_location. No real position is read: askPosition is given a
// stand-in geolocation. The coordinates are invented: a point in the open
// Atlantic.
// Run by Node's own test runner (`npm test` in web/app, decision 0501).

import assert from "node:assert/strict";
import { test } from "node:test";
import { askPosition, type GeoLike } from "../src/location.ts";
import {
  accessChoices,
  accessLine,
  answerBody,
  browserTimeoutMs,
  cardAnswers,
  cardEffect,
  composerControlOn,
  isLocationRequest,
  onLocationRequest,
  shouldAnswer,
  tellLocationRequest,
  type LocationRequest,
} from "../src/locationAsk.ts";

const asked = "2026-11-28T12:00:00.000Z";
const at = Date.parse(asked);
const pending: LocationRequest = { id: "a1b2c3d4e5f60718", turn_id: "t1", chat_id: "c1", call_id: "call_loc", decimals: 2, timeout_ms: 10_000, status: "pending", asked };

test("a pending request is answered once, and never after it was settled or long past its wait", () => {
  assert.equal(shouldAnswer(pending, new Set(), at + 1000), true);
  assert.equal(shouldAnswer(pending, new Set([pending.id]), at + 1000), false, "taken already, or seen settled");
  assert.equal(shouldAnswer({ ...pending, status: "answered" }, new Set(), at + 1000), false);
  assert.equal(shouldAnswer({ ...pending, status: "timed_out" }, new Set(), at + 1000), false);
  assert.equal(shouldAnswer(pending, new Set(), at + 10_000 + 59_000), true, "a clock a little off still answers");
  assert.equal(shouldAnswer(pending, new Set(), at + 3_600_000), false, "a request from an hour ago, read again, is over");
});

test("the event is read only when it has the request's shape, and passed on", () => {
  assert.equal(isLocationRequest(pending), true);
  assert.equal(isLocationRequest({ ...pending, id: "" }), false);
  assert.equal(isLocationRequest({ id: "x" }), false);
  assert.equal(isLocationRequest(null), false);
  const got: LocationRequest[] = [];
  const stop = onLocationRequest((r) => got.push(r));
  assert.equal(tellLocationRequest(JSON.stringify(pending)), true);
  assert.equal(tellLocationRequest("not json"), true, "a broken event does not stop the stream");
  assert.equal(tellLocationRequest(JSON.stringify({ latitude: 12.35 })), true);
  stop();
  tellLocationRequest(JSON.stringify(pending));
  assert.deepEqual(got, [pending]);
});

test("the answer carries the position the page rounded, or the browser's problem, and nothing else", async () => {
  const geo: GeoLike = {
    getCurrentPosition(found, _failed, options) {
      assert.equal(options?.enableHighAccuracy, false);
      assert.equal(options?.maximumAge, 0);
      assert.equal(options?.timeout, 8_700);
      found({ coords: { latitude: 12.345678, longitude: -45.678912 } });
    },
  };
  const got = await askPosition(geo, true, { on: true, decimals: pending.decimals, timeoutMs: browserTimeoutMs(pending) });
  assert.deepEqual(answerBody(pending, got), { request: pending.id, latitude: 12.35, longitude: -45.68 });
  const refused: GeoLike = { getCurrentPosition: (_f, failed) => failed({ code: 1 }) };
  const no = await askPosition(refused, true, { on: true, decimals: 2, timeoutMs: 1000 });
  const body = answerBody(pending, no);
  assert.equal(body.request, pending.id);
  assert.equal(body.latitude, undefined);
  assert.match(body.problem ?? "", /may not use your location/);
  const insecure = await askPosition(geo, false, { on: true, decimals: 2, timeoutMs: 1000 });
  assert.match(answerBody(pending, insecure).problem ?? "", /secure page/);
});

test("the browser's wait is a little shorter than the server's", () => {
  assert.equal(browserTimeoutMs(pending), 8_700);
  assert.equal(browserTimeoutMs({ ...pending, timeout_ms: 1_500 }), 1_000);
  assert.equal(browserTimeoutMs({ ...pending, timeout_ms: 0 }), 0);
});

test("the card has three answers, and only Allow for my account stores a policy", () => {
  assert.deepEqual(
    cardAnswers.map((a) => a.label),
    ["Allow for my account", "Allow this time", "Don't allow"],
  );
  assert.deepEqual(cardEffect("account"), { policy: "always", answer: "approve" });
  assert.deepEqual(cardEffect("once"), { answer: "approve" });
  assert.deepEqual(cardEffect("no"), { answer: "decline" });
});

test("Settings offers allowed, ask and off, which store always, ask and never", () => {
  assert.deepEqual(
    accessChoices.map((c) => [c.label, c.policy]),
    [
      ["Allowed", "always"],
      ["Ask first", "ask"],
      ["Off", "never"],
    ],
  );
  assert.match(accessLine("never"), /No agent reads your location/);
  assert.equal(accessLine("something else"), accessLine("ask"));
});

test("the composer's control is hidden unless location.composer_control is on", () => {
  assert.equal(composerControlOn([]), false);
  assert.equal(composerControlOn([{ key: "location.composer_control", value: "false" }]), false);
  assert.equal(composerControlOn([{ key: "location.composer_control", value: "true" }]), true);
});
