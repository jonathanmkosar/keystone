// Photo size (P9-06): the screen's five choices, what each says in its
// dropdown and the line under it (decision 1016), a value set elsewhere, and
// what the turn inspector says of an image it sent. The
// screen is React, which Node does not draw, so its wiring to the two
// settings is read from the source, as other tests here do.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import {
  choiceOf,
  cloudEdgeKey,
  cloudPerTokenKey,
  costLine,
  customLabel,
  customQualityLabel,
  qualityChoices,
  qualityKey,
  qualityLabel,
  qualityLine,
  qualityOf,
  localEdgeKey,
  localPerTokenKey,
  numberOf,
  optionLabel,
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

test("each choice says its name and its size in the dropdown", () => {
  assert.deepEqual(photoChoices.map(optionLabel), ["Small, 768 px", "Medium, 1,024 px", "Large, 1,568 px", "High detail, 2,576 px", "Original, as it was taken"]);
});

test("the line under a dropdown says about what a phone photo costs at the chosen size", () => {
  assert.equal(tokensFor(1024, 768, 1024), 768);
  assert.equal(tokensFor(10, 10, 0), 0);
  assert.equal(costLine("1024", 1024, "1024"), "About 770 tokens for a phone photo.");
  assert.equal(costLine("0", 1024, "0"), "About 12,000 tokens for a phone photo.");
  assert.match(costLine("2576", 1024, "2576"), /^About 4,900 tokens/);
  assert.equal(costLine("768", 0, "768"), "", "with no estimate and the default chosen the line is empty");
  assert.equal(roughly(42), "42");
  assert.equal(roughly(11907), "12,000");
});

test("the line names the default when another size is chosen, and says where a size of the person's own came from", () => {
  assert.equal(costLine("1568", 1024, "1024"), "About 1,800 tokens for a phone photo. The default is Medium.");
  assert.equal(costLine("768", 0, "1568"), "The default is Large.", "with no estimate the default is still named");
  assert.equal(costLine(" 1024 ", 1024, "1024"), "About 770 tokens for a phone photo.", "the default chosen is not named again");
  assert.equal(costLine("1200", 1024, "1024"), "About 1,100 tokens for a phone photo. Typed in Models and thinking. Pick a size here to use one of these instead.");
  assert.equal(costLine("-5", 1024, "0"), "About 12,000 tokens for a phone photo.", "below 0 is Original, as the server has it");
});

test("the quality dropdown's choices hold the setting's default, and its line says what it changes", () => {
  const uploads = JSON.parse(source("../../../settings/uploads.json")) as { settings: { key: string; default: string }[] };
  const byKey = Object.fromEntries(uploads.settings.map((s) => [s.key, s.default]));
  assert.equal(byKey[qualityKey], "85");
  assert.equal(qualityOf(byKey[qualityKey]!)?.label, "High");
  assert.deepEqual(qualityChoices.map(qualityLabel), ["Low, 60 of 100", "Medium, 75 of 100", "High, 85 of 100", "Highest, 95 of 100"]);
  for (const c of qualityChoices) assert.ok(c.quality >= 1 && c.quality <= 100, "each is a quality the server takes");
  assert.equal(qualityLine("85", "85"), "Higher keeps more detail in more bytes. The tokens stay the same.");
  assert.equal(qualityLine("95", "85"), "Higher keeps more detail in more bytes. The tokens stay the same. The default is High.");
  assert.equal(qualityLine("70", "85"), "Higher keeps more detail in more bytes. The tokens stay the same. Typed in Models and thinking. Pick one here to use one of these instead.");
  assert.equal(qualityOf(" 60 ")?.label, "Low");
  assert.equal(qualityOf("x"), null);
  assert.equal(customQualityLabel("70"), "Your own quality, 70");
});

test("the two estimates are settings of the registry", () => {
  const uploads = JSON.parse(source("../../../settings/uploads.json")) as { settings: { key: string }[] };
  const keys = uploads.settings.map((s) => s.key);
  assert.ok(keys.includes(localPerTokenKey));
  assert.ok(keys.includes(cloudPerTokenKey));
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
  assert.match(screen, /setSetting\(setting\.key, value\)/);
  assert.match(screen, /find\(localEdgeKey\)/);
  assert.match(screen, /find\(cloudEdgeKey\)/);
  assert.match(screen, /find\(qualityKey\)/);
  // A real select, named by its label, with the cost under it (decision 1016).
  assert.match(screen, /<label className="ps-name" htmlFor=\{id\}>/);
  assert.match(screen, /<select\s+id=\{id\}/);
  assert.equal(screen.match(/<select/g)?.length, 1, "one select, drawn by each row");
  assert.match(screen, /aria-describedby=\{`\$\{id\}-note`\}/);
  assert.match(screen, /void choose\(e\.target\.value\)/);
  assert.match(screen, /costLine\(local\.value, numberOf\(find\(localPerTokenKey\)\?\.value\), local\.default\)/);
  assert.match(screen, /costLine\(cloud\.value, numberOf\(find\(cloudPerTokenKey\)\?\.value\), cloud\.default\)/);
  assert.match(screen, /qualityLine\(quality\.value, quality\.default\)/);
  assert.match(screen, /label="For the model at home"/);
  assert.match(screen, /label="For cloud models"/);
  assert.match(screen, /label="Quality of a shrunken photo"/);
  assert.equal(screen.match(/<ChoiceRow/g)?.length, 3, "two longest sides and the quality");
  assert.equal(screen.match(/className="set-card/g)?.length, 1, "one card holds the rows");
  assert.doesNotMatch(screen, /role="radio"/, "the five radio rows are gone");
  assert.doesNotMatch(source("../src/photo-size.css"), /#[0-9a-fA-F]{3,8}\b/, "no colour written by hand");
  assert.match(source("../src/Attachments.tsx"), /return sentImageWords\(it\)/);
});
