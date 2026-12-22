// Models and keys, a model's row in plain words (decision 1016): the tag
// and the sentence held to the registry's classes, the facts behind
// Details, and the row's wiring, read from the source as other tests here do.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { abilityNotes, dollars, keyWarning, modelDetails, otherProvider, priceSentence, providerOf, tickAbility, whereSentence, whereTag } from "../src/modelWords.ts";
import { levelName } from "../src/thinkingWords.ts";
import type { RegisteredModel } from "../src/api.ts";

function source(path: string): string {
  return readFileSync(fileURLToPath(new URL(path, import.meta.url)), "utf8");
}

/** An invented model, as GET /api/v1/models gives one. */
function model(over: Partial<RegisteredModel["entry"]> = {}, rest: Partial<RegisteredModel> = {}): RegisteredModel {
  return {
    entry: {
      name: "example-home",
      label: "Example at home",
      adapter: "chat-completions",
      endpoint: "http://example-box.local:11434/v1",
      provider_model: "example-27b",
      context_window: 131072,
      output_limit: 8192,
      capabilities: ["thinking"],
      price: { input: 0, output: 0 },
      class: "local",
      ...over,
    },
    key_present: false,
    may_read_sensitive: true,
    ...rest,
  };
}

/** Says that what is sent stays at home, in any of the ways a sentence might. */
const staysHome = /nothing you send it leaves|stays? (at home|in the house|on this machine)|never leaves/i;

test("the registry's classes are the three this file has sentences for", () => {
  const go = source("../../../internal/models/models.go");
  const classes = [...go.matchAll(/^\tClass\w+ Class = "(\w+)"$/gm)].map((m) => m[1]);
  assert.deepEqual(classes.sort(), ["hosted", "local", "trusted"]);
  for (const c of classes) {
    assert.doesNotMatch(whereSentence(c), /does not know/, `${c} has a sentence of its own`);
    assert.notEqual(whereTag(c).word, c, `${c} has a tag of its own`);
  }
  // What each class means, as the registry says it: the sentences rest on these lines.
  assert.match(go, /ClassLocal is a model on this machine or on the home network\./);
  assert.match(go, /ClassHosted is a model run by someone else\. It never receives\s+\/\/ content from a sensitive space\./);
  assert.match(go, /return m\.Class == ClassLocal \|\| m\.Class == ClassTrusted/);
  assert.match(go, /if m\.Class == ClassLocal && !home \{/, "a local entry's endpoint is checked to be at home");
});

test("only a local model is said to keep what it is sent at home", () => {
  assert.equal(whereSentence("local"), "Runs at home. Nothing you send it leaves the house.");
  assert.equal(whereSentence("local", true), "Runs inside Keystone itself. Nothing you send it leaves the house.");
  for (const c of ["hosted", "trusted", "", "elsewhere"]) {
    for (const inProcess of [false, true]) {
      const s = whereSentence(c, inProcess);
      assert.doesNotMatch(s, staysHome, `${c || "no class"} is never said to stay at home`);
      assert.doesNotMatch(s, /at home/i);
      assert.match(s, /leaves? the house/, `${c || "no class"} says it leaves the house`);
    }
  }
});

test("hosted is never sent a sensitive space, trusted is, and each says so", () => {
  assert.match(whereSentence("hosted"), /nothing from a sensitive space is ever sent to it/);
  assert.match(whereSentence("trusted"), /marked trusted/);
  assert.match(whereSentence("trusted"), /sensitive spaces included/);
  assert.doesNotMatch(whereSentence("local"), /sensitive/, "the local sentence is the design's, whole");
});

test("the tag says where it runs, and only local is at home", () => {
  assert.deepEqual(whereTag("local"), { word: "Local", home: true });
  assert.deepEqual(whereTag("hosted"), { word: "Cloud", home: false });
  assert.deepEqual(whereTag("trusted"), { word: "Cloud, trusted", home: false });
  assert.deepEqual(whereTag("elsewhere"), { word: "elsewhere", home: false });
  assert.deepEqual(whereTag(""), { word: "Unknown", home: false });
});

test("Details holds the technical facts, in order", () => {
  const m = model({ thinking_levels: ["off", "low", "medium", "xhigh"] }, { thinking_levels: ["off", "low", "medium", "xhigh"] });
  assert.deepEqual(modelDetails(m, levelName), [
    { label: "Name in setup files", value: "example-home", mono: true },
    { label: "Adapter", value: "chat-completions" },
    { label: "Provider's model", value: "example-27b", mono: true },
    { label: "Address", value: "http://example-box.local:11434/v1", mono: true },
    { label: "Context size", value: "131,072 tokens" },
    { label: "Longest reply", value: "8,192 tokens" },
    { label: "Price", value: "None set" },
    { label: "Thinking", value: "Off, Low, Medium, Extra high" },
    { label: "Key", value: "None needed" },
  ]);
});

test("the row says what a model costs in plain words, and Details has the whole price", () => {
  assert.equal(priceSentence({ input: 0, output: 0 }), "No cost is counted for it.");
  assert.equal(priceSentence(undefined), "No cost is counted for it.");
  assert.equal(priceSentence({ input: 3, output: 15 }), "Costs about $3 for a million tokens in, $15 for a million out.");
  assert.equal(priceSentence({ input: 0.25, output: 0 }), "Costs about $0.25 for a million tokens in.");
  assert.equal(priceSentence({ input: 0, output: 1.5 }), "Costs about $1.5 for a million tokens out.");
  assert.equal(dollars(0.08), "$0.08");
  assert.equal(dollars(0.0123), "$0.012");
  assert.equal(dollars(2.5), "$2.5");
  const price = (m: RegisteredModel) => modelDetails(m, levelName).find((d) => d.label === "Price")?.value;
  assert.equal(price(model({ price: { input: 3, output: 15, cache_read: 0.3, cache_write: 3.75 } })), "$3 in, $15 out, $0.3 read from the cache, $3.75 written to the cache, for a million tokens");
  assert.equal(price(model({ price: { input: 1, output: 0 } })), "$1 in, for a million tokens");
});

test("Details says the thinking levels the route gives, or that there are none", () => {
  const thinking = (m: RegisteredModel) => modelDetails(m, levelName).find((d) => d.label === "Thinking")?.value;
  assert.equal(thinking(model({}, { thinking_levels: ["off", "high"] })), "Off, On", "a model that only turns thinking on and off");
  assert.equal(thinking(model({ thinking_levels: ["low", "max"] })), "Low, Max", "the entry's own when the route gives none");
  assert.equal(thinking(model({ thinking_levels: ["low"] }, { thinking_levels: ["medium", "high"] })), "Medium, High", "the route's list wins");
  assert.equal(thinking(model()), "No levels to pick: it thinks as it does by default");
  assert.equal(thinking(model({ capabilities: [] })), "None");
  assert.equal(thinking(model({ capabilities: undefined })), "None");
});

test("Details says the key's state, and an in-process model has no provider's model", () => {
  const key = (m: RegisteredModel) => modelDetails(m, levelName).find((d) => d.label === "Key");
  assert.deepEqual(key(model({ key: "provider.example" }, { key_present: true })), { label: "Key", value: "provider.example, stored" });
  assert.deepEqual(key(model({ key: "provider.example" })), { label: "Key", value: "provider.example, not stored", bad: true });
  const fake = modelDetails(model({ adapter: "fake", provider_model: undefined, endpoint: undefined }), levelName);
  assert.deepEqual(
    fake.map((d) => d.label),
    ["Name in setup files", "Adapter", "Context size", "Longest reply", "Price", "Thinking", "Key"],
  );
});

test("a missing key is said on the row, not only inside Details", () => {
  assert.equal(keyWarning(model()), "", "no key is named");
  assert.equal(keyWarning(model({ key: "provider.example" }, { key_present: true })), "");
  assert.equal(keyWarning(model({ key: "provider.example" })), "Its key, provider.example, is not stored, so it cannot answer. Store it under Keys.");
});

test("the row shows the plain name, the tag and the sentence, with the facts behind Details", () => {
  const screen = source("../src/Settings.tsx");
  const row = screen.slice(screen.indexOf("function ModelRow("), screen.indexOf("const classNotes"));
  assert.match(row, /useState\(false\)/, "Details starts closed");
  assert.match(row, /aria-expanded=\{open\}/);
  assert.match(row, /aria-controls=\{panel\}/);
  assert.match(row, /whereSentence\(e\.class, inProcess\)\} \{priceSentence\(e\.price\)\}/);
  assert.match(row, /whereTag\(e\.class\)/);
  assert.match(row, /modelDetails\(model, levelName\)/);
  assert.match(row, /keyWarning\(model\)/);
  assert.match(row, /\{open && \(/, "the facts are drawn only when Details is open");
  const closed = row.slice(row.indexOf("whereTag(e.class)"), row.indexOf("{open && ("));
  assert.doesNotMatch(closed, /e\.name|e\.adapter|provider_model|context_window/, "no registry name, adapter or window on the closed row");
  assert.match(row, /Edit\s*<\/button>\s*<Remove label="Remove this model"/, "Edit and Remove stay on the row");
  assert.doesNotMatch(source("../src/settings.css"), /#[0-9a-fA-F]{3,8}\b/, "no colour written by hand");
});

test("a provider is known by its adapter and its endpoint", () => {
  const list = [
    { name: "one", label: "Provider One", adapter: "anthropic", endpoint: "https://api.provider-one.example", key: "provider.one" },
    { name: "two", label: "Provider Two", adapter: "chat_completions", endpoint: "https://api.provider-two.example/v1", key: "provider.two" },
  ];
  assert.equal(providerOf(list, "anthropic", " https://api.provider-one.example/ ")?.name, "one");
  assert.equal(providerOf(list, "chat_completions", "https://api.provider-one.example"), undefined, "the address of one, spoken to as another");
  assert.equal(providerOf(list, "anthropic", ""), undefined);
  assert.ok(!list.some((p) => p.name === otherProvider));
});

test("both forms offer the providers, and each can be left for something else", () => {
  const screen = source("../src/Settings.tsx");
  for (const [from, to] of [["function KeyForm(", "function ModelRow("], ["function ModelForm(", "saveButton"]]) {
    const start = screen.indexOf(from);
    const end = screen.indexOf(to, start);
    const form = screen.slice(start, end < 0 ? undefined : end);
    assert.match(form, /providers\.map\(/, from);
    assert.match(form, /Something else/, from);
  }
});

test("an ability that stands alone clears the others, and a chat's clears it", () => {
  const chat = ["tools", "vision", "files", "thinking"];
  assert.deepEqual(chat.reduce((caps, c) => tickAbility(caps, c, true), [] as string[]), chat);
  assert.deepEqual(tickAbility(chat, "decision", true), ["decision"]);
  assert.deepEqual(tickAbility(["decision"], "embedding", true), ["embedding"]);
  assert.deepEqual(tickAbility(["embedding"], "tools", true), ["tools"]);
  assert.deepEqual(tickAbility(chat, "vision", false), ["tools", "files", "thinking"]);
  for (const c of [...chat, "embedding", "decision"]) assert.ok(abilityNotes[c], c);
});
