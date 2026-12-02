// The proof of P10-21 for what the page works out about the new chat
// screen's suggestions: reading the server's answer and leaving out what it
// does not understand, showing none in an incognito new chat, the icon for
// each source, where a press goes, and the row's styles being drawn from
// the tokens. Invented names only.

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { appPath, pathFor, readSuggestions, runPath, runProblem, shownSuggestions, sourceIcon, type Suggestion } from "../src/suggestionRules.ts";

const answer = {
  on: true,
  suggestions: [
    { kind: "needs_you", source: "connector", label: "Reconnect Google", says: "Google's sign-in no longer works.", action: { type: "open", to: "/settings/connectors" } },
    { kind: "run", source: "schedule", label: "Run my morning brief", says: "Run Morning brief now.", action: { type: "run_schedule", schedule_id: "s1" } },
    { kind: "continue", source: "chat", label: "Continue Lighthouse rota", says: "Open it.", action: { type: "open_chat", chat_id: "c 1/2" } },
    { kind: "standing", source: "wiki", label: "Ask my wiki", says: "", action: { type: "compose", text: "Look in my wiki for " } },
    { kind: "standing", source: "research", label: "Start a research report", says: "", action: { type: "research" } },
  ],
};

test("the server's answer is read in its order", () => {
  const got = readSuggestions(answer);
  assert.deepEqual(
    got.map((s) => s.label),
    ["Reconnect Google", "Run my morning brief", "Continue Lighthouse rota", "Ask my wiki", "Start a research report"],
  );
  assert.equal(got[0].kind, "needs_you");
  assert.deepEqual(got[1].action, { type: "run_schedule", schedule_id: "s1" });
});

test("off, missing or malformed answers offer none", () => {
  for (const bad of [undefined, null, 4, "x", {}, { on: true }, { on: false, suggestions: answer.suggestions }, { on: true, suggestions: "no" }]) {
    assert.deepEqual(readSuggestions(bad), []);
  }
});

test("a suggestion the page does not understand is left out, and the rest stay", () => {
  const ok = answer.suggestions[1];
  const got = readSuggestions({
    on: true,
    suggestions: [
      { ...ok, kind: "learned" }, // a kind from a newer server
      { ...ok, source: "calendar" },
      { ...ok, label: "  " },
      { ...ok, action: { type: "send", text: "Do it now" } }, // nothing here ever sends
      { ...ok, action: { type: "run_schedule" } },
      { ...ok, action: { type: "open_chat", chat_id: "" } },
      { ...ok, action: { type: "compose", text: "" } },
      { ...ok, action: { type: "open", to: "https://example.com/elsewhere" } },
      { ...ok, action: null },
      null,
      ok,
    ],
  });
  assert.deepEqual(got, [{ ...ok }]);
});

test("a button only ever opens a path inside Keystone", () => {
  for (const to of ["/settings/connectors", "/scheduled", "/chats/abc"]) assert.equal(appPath(to), to);
  for (const to of ["", "settings", "//example.com", "https://example.com", "/\\example.com", "/a\nb", "/go?to=http://example.com", 7, null, undefined]) {
    assert.equal(appPath(to), null, String(to));
  }
});

test("an incognito new chat shows none", () => {
  const list = readSuggestions(answer);
  assert.equal(shownSuggestions(list, false).length, 5);
  assert.deepEqual(shownSuggestions(list, true), []);
});

test("each source has its icon", () => {
  assert.equal(sourceIcon("connector"), "plug");
  assert.equal(sourceIcon("schedule"), "scheduled");
  assert.equal(sourceIcon("chat"), "chats");
  assert.equal(sourceIcon("research"), "search");
  assert.equal(sourceIcon("wiki"), "memory");
  const icons = readFileSync(new URL("../src/Icon.tsx", import.meta.url), "utf8");
  for (const name of ["plug", "scheduled", "chats", "search", "memory"]) assert.match(icons, new RegExp(`\\n  ${name}: `), `Icon.tsx draws ${name}`);
});

test("where a press goes", () => {
  const [reconnect, run, carryOn, wiki, research] = readSuggestions(answer) as Suggestion[];
  assert.equal(pathFor(reconnect.action), "/settings/connectors");
  assert.equal(pathFor(carryOn.action), "/chats/c%201%2F2");
  // These do something on the screen and go nowhere by themselves.
  for (const s of [run, wiki, research]) assert.equal(pathFor(s.action), null);
  assert.equal(runPath({ chat_id: "r 1" }), "/chats/r%201");
  assert.equal(runPath({}), "/scheduled");
  assert.equal(runPath({ chat_id: "" }), "/scheduled");
});

test("why a run did not start", () => {
  assert.match(runProblem("Run my morning brief", "failed", "run_open"), /already running/);
  assert.match(runProblem("Run my morning brief", "missing", "not_found"), /no longer there/);
  assert.match(runProblem("Run my morning brief", "signed-out", ""), /signed out/);
  assert.match(runProblem("Run my morning brief", "not-ready", ""), /“Run my morning brief” could not be started/);
});

test("the row is drawn from the tokens: real buttons, 44 pixels, a focus ring, the soft accent", () => {
  const css = readFileSync(new URL("../src/suggestions.css", import.meta.url), "utf8");
  assert.doesNotMatch(css.replace(/\/\*[\s\S]*?\*\//g, ""), /#[0-9a-fA-F]{3,8}\b|rgb\(|hsl\(/, "no colour is written out");
  assert.match(css, /\.suggestion \{[^}]*min-height: 44px/);
  assert.match(css, /\.suggestion:focus-visible \{[^}]*outline: 2px solid var\(--accent\)/);
  assert.match(css, /\.suggestion\.is-needed \{[^}]*background: var\(--soft\);[^}]*color: var\(--softink\)/);
  const row = readFileSync(new URL("../src/Suggestions.tsx", import.meta.url), "utf8");
  assert.match(row, /<button type="button" className=\{s\.kind === "needs_you" \? "suggestion is-needed" : "suggestion"\}/);
});
