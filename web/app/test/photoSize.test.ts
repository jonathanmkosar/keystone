// Photo size (P9-06): the screen's five choices and what each says, a value
// set elsewhere, and what the turn inspector says of an image it sent. The
// screen is React, which Node does not draw, so its wiring to the two
// settings is read from the source, as other tests here do.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import {
  choiceLine,
  choiceOf,
  cloudEdgeKey,
  customLabel,
  localEdgeKey,
  numberOf,
  phoneSizeAt,
  photoChoices,
  roughly,
  sentImageWords,
  tokensFor,
} from "../src/photoSize.ts";

function source(path: string): string {
  return readFileSync(fileURLToPath(new URL(path, import.meta.url)), "utf8");
}

test("the five choices are the owner's, smallest first and Original last", () => {
  assert.deepEqual(
    photoChoices.map((c) => [c.label, c.edge]),
    [
      ["Small", 768],
      ["Medium", 1024],
      ["Large", 1568],
      ["High detail", 2576],
      ["Original", 0],
    ],
  );
});

test("the defaults of the settings are among the choices", () => {
  const uploads = JSON.parse(source("../../../settings/uploads.json")) as { settings: { key: string; default: string }[] };
  const byKey = Object.fromEntries(uploads.settings.map((s) => [s.key, s.default]));
  assert.equal(byKey[localEdgeKey], "1024");
  assert.equal(byKey[cloudEdgeKey], "1568");
  assert.equal(choiceOf(byKey[localEdgeKey]!)?.label, "Medium");
  assert.equal(choiceOf(byKey[cloudEdgeKey]!)?.label, "Large");
});

test("a phone photo is never made larger, and keeps its shape", () => {
  assert.deepEqual(phoneSizeAt(1024), { width: 1024, height: 768 });
  assert.deepEqual(phoneSizeAt(768), { width: 768, height: 576 });
  assert.deepEqual(phoneSizeAt(0), { width: 4032, height: 3024 });
  assert.deepEqual(phoneSizeAt(9000), { width: 4032, height: 3024 });
});

test("each choice says its size and about what a phone photo costs", () => {
  assert.equal(tokensFor(1024, 768, 1024), 768);
  assert.equal(tokensFor(10, 10, 0), 0);
  assert.equal(choiceLine(1024, 1024), "1,024 px on the long side · about 770 tokens a photo");
  assert.equal(choiceLine(0, 1024), "As it was taken · about 12,000 tokens a photo");
  assert.match(choiceLine(2576, 1024), /about 4,900 tokens/);
  assert.equal(choiceLine(768, 0), "768 px on the long side", "with no estimate the line has none");
  assert.equal(roughly(42), "42");
  assert.equal(roughly(11907), "12,000");
});

test("a value set on General is shown as the person's own size", () => {
  assert.equal(choiceOf("1568")?.label, "Large");
  assert.equal(choiceOf(" 0 ")?.label, "Original");
  assert.equal(choiceOf("-5")?.label, "Original", "below 0 the server sends as stored");
  assert.equal(choiceOf("1200"), null);
  assert.equal(choiceOf("big"), null);
  assert.equal(customLabel("1200"), "Your own size, 1,200 px");
  assert.equal(numberOf("750"), 750);
  assert.equal(numberOf(undefined), 0);
  assert.equal(numberOf("x"), 0);
});

test("the inspector says the size an image went at", () => {
  assert.equal(
    sentImageWords({ width: 1024, height: 768, from_width: 4032, from_height: 3024, tokens: 768 }),
    "sent at 1024 × 768, shrunk from 4032 × 3024, about 770 tokens",
  );
  assert.equal(sentImageWords({ width: 300, height: 200, from_width: 300, from_height: 200, kept: "small", tokens: 59 }), "sent as stored, 300 × 200, within the size, about 59 tokens");
  assert.equal(sentImageWords({ width: 4032, height: 3024, from_width: 4032, from_height: 3024, kept: "original" }), "sent as stored, 4032 × 3024");
  assert.equal(sentImageWords({ width: 20, height: 40, from_width: 20, from_height: 40 }), "sent at 20 × 40, turned upright");
  assert.equal(sentImageWords({ kept: "unreadable", unread: "image: unknown format" }), "sent as stored: it could not be read to shrink it (image: unknown format)");
  assert.equal(sentImageWords({}), "sent as an image", "a record from before P9-06 says what it did");
});

test("the screen keeps each choice in its own setting, and the inspector uses these words", () => {
  const screen = source("../src/PhotoSettings.tsx");
  assert.match(screen, /setSetting\(setting\.key, String\(edge\)\)/);
  assert.match(screen, /find\(localEdgeKey\)/);
  assert.match(screen, /find\(cloudEdgeKey\)/);
  assert.match(screen, /role="radio"\s+aria-checked=\{on\}/);
  assert.doesNotMatch(source("../src/photo-size.css"), /#[0-9a-fA-F]{3,8}\b/, "no colour written by hand");
  assert.match(source("../src/Attachments.tsx"), /return sentImageWords\(it\)/);
});
