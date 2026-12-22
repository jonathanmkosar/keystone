// Models and keys, Paste JSON (decision 1087): what a pasted text is read as.
import { test } from "node:test";
import assert from "node:assert/strict";
import { entryTitle, parseModels, pasteButton, pasteExample } from "../src/modelJson.ts";

const one = '{"name": "example-one", "label": "Example One"}';
const two = '{"name": "example-two", "label": "A {brace} and a \\" quote"}';
const names = (text: string) => parseModels(text).entries.map((e) => e.name);

test("one model, a list, a models object and several in a row are read", () => {
  assert.deepEqual(names(one), ["example-one"]);
  for (const text of [`[${one}, ${two}]`, `{"models": [${one}, ${two}]}`, `${one}\n\n${two}`, `${one},\n${two},`]) {
    assert.deepEqual(names(text), ["example-one", "example-two"], text);
    assert.equal(parseModels(text).problem, "");
  }
});

test("a code block's marks and a phone's curly quotes are taken", () => {
  assert.deepEqual(names("```json\n" + one + "\n```\n```json\n" + two + "\n```"), ["example-one", "example-two"]);
  assert.deepEqual(names("{\u201cname\u201d: \u201cexample-one\u201d}"), ["example-one"]);
});

test("the example is a model", () => {
  assert.deepEqual(names(pasteExample), ["example-large"]);
});

test("an empty box says nothing, and a slip is said without the text", () => {
  assert.deepEqual(parseModels("  "), { entries: [], problem: "" });
  for (const text of ["sk-test-invented", one.slice(0, -1), one + " and more", one + "}", "[]", '"example"', "[1]", '{"label": "No name"}', `[${one}, ${one}]`]) {
    const got = parseModels(text);
    assert.deepEqual(got.entries, [], text);
    assert.notEqual(got.problem, "", text);
    assert.ok(!got.problem.includes("invented"), text);
  }
});

test("the words count the models", () => {
  assert.equal(pasteButton(1), "Add the model");
  assert.equal(pasteButton(3), "Add 3 models");
  assert.equal(entryTitle(parseModels(one).entries[0]), "Example One");
  assert.equal(entryTitle(parseModels('{"name": "bare"}').entries[0]), "bare");
});
