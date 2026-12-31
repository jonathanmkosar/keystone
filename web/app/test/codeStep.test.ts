import assert from "node:assert/strict";
import { test } from "node:test";
import { codeOf, codeWords } from "../src/codeWords.ts";

// Code it wrote (P25-01), as a step. The code is invented.
const input = JSON.stringify({ what: "Adding up the jars.", code: "return 7\n", files: ["jars.csv"], tools: ["web_fetch", "weather_current"] });

test("a run of code is named by what it does", () => {
  const line = codeWords("Adding up the jars.");
  assert.equal(line.running, "Running code: Adding up the jars");
  assert.equal(line.done, "Ran code: Adding up the jars");
  assert.equal(codeWords(undefined).done, "Ran code");
});

test("opened, it shows the code and what it was given", () => {
  assert.equal(codeOf("run_code", input), "// It may read: jars.csv\n// It may use: web_fetch, weather_current\nreturn 7");
  assert.equal(codeOf("run_code", '{"code":"return 1"}'), "return 1");
  assert.equal(codeOf("web_fetch", '{"code":"x"}'), "");
});
