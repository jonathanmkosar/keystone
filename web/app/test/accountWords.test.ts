import { test } from "node:test";
import assert from "node:assert/strict";
import { changedWords, deviceLine, deviceName, passwordProblem } from "../src/accountWords.ts";

const ago = () => "3 hours ago";
const day = () => "Nov 2";
const phone = { device: "Safari on iPhone", method: "password", created: "2026-11-02T09:00:00Z", seen: "2026-11-05T09:00:00Z", current: false };

test("a device says what it is, when it was used and how it signed in", () => {
  assert.equal(deviceName(phone), "Safari on iPhone");
  assert.equal(deviceName({ ...phone, device: undefined }), "A device Keystone does not know");
  assert.equal(deviceLine(phone, ago, day), "Last used 3 hours ago · signed in with your password on Nov 2");
  assert.equal(deviceLine({ ...phone, current: true }, ago, day), "This device · signed in with your password on Nov 2");
  assert.equal(deviceLine({ ...phone, seen: undefined, method: "passkey" }, ago, day), "Signed in with a passkey on Nov 2");
});

test("a new password is long enough and typed the same twice", () => {
  assert.equal(passwordProblem("short", "short", 12), "Use 12 characters or more.");
  assert.equal(passwordProblem("a long invented one", "another invented one", 12), "The two do not match.");
  assert.equal(passwordProblem("a long invented one", "a long invented one", 12), "");
});

test("a change says which devices it signed out", () => {
  assert.equal(changedWords(0), "Changed.");
  assert.equal(changedWords(1), "Changed. 1 other device was signed out.");
  assert.equal(changedWords(3), "Changed. 3 other devices were signed out.");
});
