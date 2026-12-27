// The Google client's rules on the screen (decision 1106). Every value is
// invented.

import assert from "node:assert/strict";
import { test } from "node:test";
import { backToApp, readGoogleFile, returnFor, returnProblem } from "../src/googleClientWords.ts";

test("Google's file fills in the client, and another file says why it cannot", () => {
  const web = { client_id: "invented-id", client_secret: "invented-word", redirect_uris: ["https://keystone.example/settings/connectors/google", 4] };
  assert.deepEqual(readGoogleFile(JSON.stringify({ web })), { id: "invented-id", secret: "invented-word", returns: ["https://keystone.example/settings/connectors/google"] });
  assert.match(readGoogleFile(JSON.stringify({ installed: web })) as string, /Web application/);
  for (const text of ["", "invented-word", "null", "[]", '{"web":{"client_id":"invented-id"}}']) {
    const said = readGoogleFile(text);
    assert.equal(typeof said, "string", text);
    assert.ok(!(said as string).includes("invented"), "what was pasted is not repeated");
  }
});

test("a return address is one Google takes", () => {
  assert.equal(returnFor("https://keystone.example"), "https://keystone.example/settings/connectors/google");
  assert.equal(returnFor("http://localhost:9080"), "http://localhost:9080/settings/connectors/google");
  assert.equal(returnFor("http://192.0.2.4:9080"), "", "Google refuses http but for localhost");
  assert.match(returnProblem("keystone.example"), /https/);
  assert.match(returnProblem("https://keystone.example/"), /ends with/);
  assert.match(returnProblem("https://keystone.example/settings/connectors/google?x=1"), /ends with/);
});

test("a sign-in the phone app started goes back to the app, with what Google sent alone", () => {
  const at = "/settings/connectors/google";
  assert.equal(backToApp(at, "?state=app.one&code=4%2Fab&scope=email&other=1"), "keystone://google?state=app.one&code=4%2Fab");
  assert.equal(backToApp(at + "/", "?state=app.one&error=access_denied"), "keystone://google?state=app.one&error=access_denied");
  assert.equal(backToApp(at, "?state=one&code=2"), "", "the web's own is finished by the page");
  assert.equal(backToApp(at, ""), "");
  assert.equal(backToApp("/settings/connectors", "?state=app.one"), "");
});
