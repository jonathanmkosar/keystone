// The admin's connectors on the screen (P7-10): a state's words and pill,
// when one is back, a count against its cap less the reserve, and a
// person's general_off switched one name at a time. Run by Node's own test
// runner (`npm test` in web/app, decision 0501).

import assert from "node:assert/strict";
import { test } from "node:test";
import { againstWords, backWords, connectorStateWords, namesOf, usedPercent, withSwitch } from "../src/sharedConnectorWords.ts";

test("each state has words and a tone, and a connector switched off reads as off", () => {
  assert.deepEqual(connectorStateWords("ready"), { text: "Ready", tone: "ok" });
  assert.deepEqual(connectorStateWords("out"), { text: "Out of calls", tone: "warn" });
  assert.deepEqual(connectorStateWords("refused"), { text: "Token refused", tone: "bad" });
  assert.deepEqual(connectorStateWords("ready", false), { text: "Off", tone: "idle" });
  assert.equal(connectorStateWords("something new").text, "Not known");
});

test("when a connector is back", () => {
  const now = Date.parse("2026-11-28T10:00:00Z");
  assert.equal(backWords("cooling", "2026-11-28T10:00:20Z", now), "back in under a minute");
  assert.equal(backWords("out", "2026-11-28T10:30:00Z", now), "back in 30 minutes");
  assert.equal(backWords("out", "2026-11-29T00:00:00Z", now), "back in about 14 hours");
  assert.equal(backWords("refused", undefined, now), "until its token is changed");
  assert.equal(backWords("ready", undefined, now), "");
  assert.equal(backWords("failing", undefined, now), "when is not known");
});

test("a count against its cap names the reserve", () => {
  assert.equal(againstWords(12, 100, 80), "12 of 80 (100 less the reserve)");
  assert.equal(againstWords(12, 100, 100), "12 of 100");
  assert.equal(againstWords(12, 0, 0), "12");
  assert.equal(usedPercent(40, 80), 50);
  assert.equal(usedPercent(90, 80), 100);
  assert.equal(usedPercent(5, 0), null);
});

test("a person's general connectors are switched off one name at a time", () => {
  assert.deepEqual(namesOf("weather, notes  notes;files"), ["weather", "notes", "files"]);
  assert.equal(withSwitch("", "weather", true), "weather");
  assert.equal(withSwitch("weather", "notes", true), "weather, notes");
  assert.equal(withSwitch("weather, notes", "weather", false), "notes");
  assert.equal(withSwitch("notes", "notes", false), "");
});
