// The Thinking control's words and rules (P10-17): the levels' plain names,
// the nearest level, which must agree with the server's
// (internal/models/thinking_test.go), and the line under the menu.
// Run by Node's own test runner (`npm test` in web/app, decision 0501).

import assert from "node:assert/strict";
import { test } from "node:test";
import { appliedLevel, isBinary, levelName, levelOrder, nearestLevel, sortLevels, thinkingFoot, thinkingItems, thinkingState } from "../src/thinkingWords.ts";

const qwen = ["off", "low", "medium", "xhigh"];
const graded = ["low", "medium", "high"];
const binary = ["off", "high"];

test("each level has a plain name", () => {
  assert.deepEqual(
    levelOrder.map((l) => levelName(l)),
    ["Off", "Low", "Medium", "High", "Extra high", "Max"],
  );
  assert.equal(levelName("auto"), "Auto");
});

test("a model that only turns thinking on and off names its level On", () => {
  assert.equal(isBinary(binary), true);
  assert.equal(levelName("high", binary), "On");
  assert.equal(levelName("off", binary), "Off");
  assert.equal(isBinary(qwen), false);
  assert.equal(levelName("xhigh", qwen), "Extra high");
  assert.equal(isBinary(["low", "high"]), false);
});

test("the nearest level agrees with the server's", () => {
  const cases: [string[], string, string][] = [
    [qwen, "medium", "medium"],
    [qwen, "high", "medium"], // a tie goes to the lower
    [qwen, "max", "xhigh"],
    [qwen, "off", "off"],
    [graded, "off", "low"],
    [graded, "xhigh", "high"],
    [binary, "low", "high"], // a level that thinks never goes to off
    [binary, "off", "off"],
    [[], "low", ""],
    [graded, "extreme", ""],
  ];
  for (const [levels, want, gets] of cases) assert.equal(nearestLevel(levels, want), gets, `${levels.join(",")} ${want}`);
});

test("the menu offers Auto and exactly the levels the model lists, lowest first", () => {
  assert.deepEqual(thinkingItems(["xhigh", "off", "low", "medium"]), ["auto", "off", "low", "medium", "xhigh"]);
  assert.deepEqual(sortLevels(["max", "loud", "low", "low"]), ["low", "max"]);
  assert.deepEqual(sortLevels(undefined), []);
});

test("a choice the model does not take shows the level it gets, and the line says so", () => {
  const view = { choice: "high", levels: qwen, onAuto: false };
  assert.equal(appliedLevel(view), "medium");
  assert.equal(thinkingState(view), "Medium");
  assert.equal(thinkingFoot(view, false), "This model does not take high, so it gets medium.");
  const onBinary = { choice: "low", levels: binary, onAuto: false };
  assert.equal(thinkingState(onBinary), "On");
  assert.equal(thinkingFoot(onBinary, false), "This model does not take low, so it gets on.");
});

test("Auto stays Auto, and a level on Auto is moved for each message's model", () => {
  assert.equal(thinkingState({ choice: "auto", levels: graded, onAuto: false }), "Auto");
  assert.equal(thinkingFoot({ choice: "medium", levels: graded, onAuto: true }, false), "On Auto, each message's model gets the nearest level it takes.");
  assert.equal(thinkingFoot({ choice: "medium", levels: graded, onAuto: false }, true), "The new chat starts with the level you picked.");
  assert.match(thinkingFoot({ choice: "auto", levels: graded, onAuto: false }, false), /^Used from your next message/);
});
