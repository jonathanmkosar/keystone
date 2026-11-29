// Signing in from the chat on the screen (P10-10): which events are cards,
// the answers a card sends, when a card still waits, and the words. Run by
// Node's own test runner (`npm test` in web/app, decision 0501). Every name
// is invented.

import assert from "node:assert/strict";
import { test } from "node:test";
import { siteLine } from "../src/signInWords.ts";
import { codeAnswer, isSignInRequest, onSignInRequest, passwordLine, settledWords, signInAnswer, stillWaiting, tellSignInRequest, type SignInRequest } from "../src/signInCardWords.ts";

const card: SignInRequest = {
  id: "c1",
  turn_id: "t1",
  chat_id: "chat1",
  call_id: "call_signin",
  card: "sign_in",
  site: "harbour.example",
  site_id: "0123456789abcdef0123456789abcdef",
  timeout_ms: 600000,
  status: "pending",
  asked: "2026-11-28T10:00:00Z",
};

test("a card event is passed on, and anything else is passed over", () => {
  const got: SignInRequest[] = [];
  const off = onSignInRequest((r) => got.push(r));
  assert.equal(tellSignInRequest(JSON.stringify(card)), true);
  assert.equal(tellSignInRequest(JSON.stringify({ ...card, card: "password" })), true);
  assert.equal(tellSignInRequest("{not json"), true);
  assert.equal(tellSignInRequest(JSON.stringify({ ...card, status: "maybe" })), true);
  off();
  tellSignInRequest(JSON.stringify(card));
  assert.equal(got.length, 1);
  assert.equal(got[0].site, "harbour.example");
  assert.equal(isSignInRequest({ ...card, id: "" }), false);
  assert.equal(isSignInRequest(null), false);
});

test("the sign-in card sends the user name trimmed and the password as typed", () => {
  assert.deepEqual(signInAnswer("c1", "  ada@harbour.example ", " tide chart ", true), { request: "c1", username: "ada@harbour.example", password: " tide chart ", remember: true });
  assert.deepEqual(signInAnswer("c1", "ada", "x", false), { request: "c1", username: "ada", password: "x", remember: false });
  assert.equal(typeof signInAnswer("c1", " ", "x", true), "string");
  assert.equal(typeof signInAnswer("c1", "ada", "", true), "string");
});

test("the code card sends letters, digits, spaces and dashes, at most 32", () => {
  assert.deepEqual(codeAnswer("c2", " 731 904 "), { request: "c2", code: "731 904" });
  assert.deepEqual(codeAnswer("c2", "AB-12"), { request: "c2", code: "AB-12" });
  assert.equal(typeof codeAnswer("c2", ""), "string");
  assert.equal(typeof codeAnswer("c2", "73<1"), "string");
  assert.equal(typeof codeAnswer("c2", "1".repeat(33)), "string");
});

test("a card waits while it is pending and its time has not run out", () => {
  const asked = Date.parse(card.asked);
  assert.equal(stillWaiting(card, asked + 1000), true);
  assert.equal(stillWaiting(card, asked + 600001), false);
  assert.equal(stillWaiting({ ...card, status: "answered" }, asked), false);
  assert.equal(stillWaiting({ ...card, asked: "" }, asked), true);
});

test("the words a card and a site's row say", () => {
  assert.equal(settledWords({ ...card, status: "answered" }), "Keystone is signing in to harbour.example.");
  assert.equal(settledWords({ ...card, card: "code", status: "answered" }), "Code sent. Keystone goes on signing in.");
  assert.equal(settledWords({ ...card, status: "not_now" }), "Not now. The agent was told.");
  assert.equal(settledWords({ ...card, status: "timed_out" }), "Nobody answered in time, so the agent was told.");
  assert.equal(settledWords(card), "");
  assert.equal(passwordLine({}), "No password saved.");
  assert.equal(passwordLine({ password: true, signin: "self" }), "Password saved. Signs in by itself.");
  assert.equal(passwordLine({ password: true, signin: "ask" }), "Password saved. Asks you first each time.");
  const s = { id: "a", domain: "harbour.example", sensitive: false, added: "", signed_in: "", used: "", password: true, signin: "self" };
  assert.equal(siteLine(s, new Date()), "Not signed in yet. The agent signs in from the chat with your saved password.");
});
