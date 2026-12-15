// Sign-in through Cloudflare Access on the screen (P2-06): what the page
// does with each answer of the Access door, and where it may be sent after
// sign-out. Run by Node's own test runner (`npm test` in web/app, decision
// 0501). Every name and address is invented.

import assert from "node:assert/strict";
import { test } from "node:test";
import { accessWords, leaveTo, readAccessError, readAccessReply, sitePath } from "../src/accessWords.ts";

const person = { id: "0123456789abcdef", name: "Test Person One" };

test("a person the door signed in goes straight into the app", () => {
  assert.deepEqual(readAccessReply({ state: "signed_in", person, session: { method: "cloudflare-access" } }), { state: "signed-in", person });
});

test("with no token, or Access off, the sign-in card is shown as ever", () => {
  assert.deepEqual(readAccessReply({ state: "none" }), { state: "card" });
});

test("a verified email that is nobody's gets the plain page, with the way out of Cloudflare", () => {
  assert.deepEqual(readAccessReply({ state: "no_account", email: "nobody.here@example.test", sign_out: "/cdn-cgi/access/logout" }), {
    state: "no-account",
    email: "nobody.here@example.test",
    signOut: "/cdn-cgi/access/logout",
  });
  assert.deepEqual(readAccessReply({ state: "no_account" }), { state: "no-account", email: "", signOut: "" });
  assert.equal(accessWords.noAccount("nobody.here@example.test"), "nobody.here@example.test has no Keystone account.");
  assert.equal(accessWords.noAccount(""), "This email has no Keystone account.");
});

test("an answer the page does not know is the card, never a way in", () => {
  for (const data of [undefined, null, "signed_in", 7, {}, { state: "signed_in" }, { state: "signed_in", person: { id: "", name: "x" } }, { state: "signed_in", person: "x" }, { state: "something new" }]) {
    assert.deepEqual(readAccessReply(data), { state: "card" });
  }
});

test("a refused token and keys that could not be fetched fall back to the card; a disabled person does not", () => {
  assert.deepEqual(readAccessError("access_refused", "sign-in refused"), { state: "card" });
  assert.deepEqual(readAccessError("access_unavailable", ""), { state: "card" });
  assert.deepEqual(readAccessError("", ""), { state: "card" });
  assert.deepEqual(readAccessError("disabled", "This account is disabled. Ask the admin to enable it."), {
    state: "disabled",
    said: "This account is disabled. Ask the admin to enable it.",
  });
  assert.deepEqual(readAccessError("disabled", ""), { state: "disabled", said: accessWords.disabled });
});

test("the page is only ever sent to a path on this site", () => {
  assert.equal(sitePath("/cdn-cgi/access/logout"), "/cdn-cgi/access/logout");
  for (const bad of ["https://elsewhere.example.test/", "//elsewhere.example.test", "/\\elsewhere.example.test", "cdn-cgi/access/logout", "javascript:alert(1)", "/a b", "/a\nb", "", undefined, 7, null]) {
    assert.equal(sitePath(bad), "");
  }
  assert.equal(leaveTo({ signed_out: true, leave_to: "/cdn-cgi/access/logout" }), "/cdn-cgi/access/logout");
  assert.equal(leaveTo({ signed_out: true }), "");
  assert.equal(leaveTo({ signed_out: true, leave_to: "https://elsewhere.example.test/" }), "");
  assert.equal(leaveTo(undefined), "");
  assert.equal(readAccessReply({ state: "no_account", email: "a@example.test", sign_out: "//elsewhere.example.test" }).state, "no-account");
  assert.deepEqual(readAccessReply({ state: "no_account", email: "a@example.test", sign_out: "//elsewhere.example.test" }), { state: "no-account", email: "a@example.test", signOut: "" });
});
