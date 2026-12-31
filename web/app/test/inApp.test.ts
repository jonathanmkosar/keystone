// The word that says a page is open inside the iPhone app.

import assert from "node:assert/strict";
import { test } from "node:test";
import { inApp } from "../src/inApp.ts";

const phone = "Mozilla/5.0 (iPhone; CPU iPhone OS 27_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko)";

test("only a page the app opened says it is in the app", () => {
  assert.equal(inApp(`${phone} KeystoneApp`), true);
  assert.equal(inApp(`${phone} KeystoneApp/1.0`), true);
  assert.equal(inApp(`${phone} Version/27.0 Mobile/15E148 Safari/604.1`), false);
  assert.equal(inApp(`${phone} NotKeystoneApp`), false);
  assert.equal(inApp(""), false);
});
