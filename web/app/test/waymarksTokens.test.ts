// The proof of what Keystone says when Waymarks no longer knows a token it
// keeps (decision 1018): the home screen's notice, the folded row's state,
// the sentence beside Connect Waymarks again and the setup form's words,
// and that the screens read the route and send no token. Invented names only.

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { noticeWords, refusedFold, refusedSetupWords, refusedTokens, refusedWords, stops, type TokenState, type Tokens } from "../src/waymarksTokens.ts";

function token(name: string, title: string, state: TokenState["state"]): TokenState {
  return { name, title, secret: `knowledge.waymarks.${name}`, state };
}

const reader = (state: TokenState["state"]) => token("reader", "Reading your wiki", state);
const intake = (state: TokenState["state"]) => token("intake", "Saving what Keystone learns", state);
const embedder = (state: TokenState["state"]) => token("embedder", "Search by meaning", state);
const lint = (state: TokenState["state"]) => token("lint", "Wiki upkeep: lint", state);

function answer(...tokens: TokenState[]): Tokens {
  const refused = tokens.filter((t) => t.state === "refused").length;
  const unreachable = tokens.length > 0 && tokens.every((t) => t.state === "unreachable");
  return { tokens, refused, unreachable };
}

test("nothing is said while every token is known, or there is none", () => {
  assert.equal(noticeWords(undefined), null);
  assert.equal(noticeWords(answer()), null);
  assert.equal(noticeWords(answer(reader("known"), intake("known"), lint("known"))), null);
  assert.deepEqual(refusedTokens(undefined), []);
  assert.equal(refusedFold([]), "");
  assert.equal(refusedWords([]), "");
  assert.equal(refusedSetupWords([]), "");
});

test("a refused token says what has stopped, in plain words", () => {
  assert.equal(stops(reader("refused")), "Keystone cannot read your wiki, so chats recall nothing from it.");
  assert.equal(stops(intake("refused")), "Keystone cannot save what it learns to your wiki.");
  assert.equal(stops(embedder("refused")), "Search by meaning has stopped: new and changed pages get no vector.");
  assert.equal(stops(lint("refused")), "Wiki upkeep: lint cannot run.");
});

test("the home screen's notice names each refused token's loss and offers to connect again", () => {
  const one = noticeWords(answer(reader("refused"), intake("known")));
  assert.deepEqual(one, {
    head: "Waymarks no longer knows a token Keystone keeps",
    lines: ["Keystone cannot read your wiki, so chats recall nothing from it."],
    reconnect: true,
  });
  const two = noticeWords(answer(reader("refused"), intake("refused"), embedder("known")));
  assert.equal(two?.head, "Waymarks no longer knows 2 tokens Keystone keeps");
  assert.equal(two?.lines.length, 2);
  assert.equal(two?.reconnect, true);
});

test("a Waymarks that does not answer is said to be out of reach, with nothing to connect", () => {
  const n = noticeWords(answer(reader("unreachable"), intake("unreachable")));
  assert.equal(n?.head, "Your wiki cannot be reached");
  assert.equal(n?.reconnect, false);
  // One token that could not be asked, beside one that was, is not the whole store out of reach.
  assert.equal(noticeWords(answer(reader("known"), intake("unreachable"))), null);
});

test("the fold says how many tokens were refused and what connecting again does", () => {
  const one = [reader("refused")];
  const two = [reader("refused"), lint("refused")];
  assert.equal(refusedFold(one), "1 token refused");
  assert.equal(refusedFold(two), "2 tokens refused");
  assert.equal(refusedWords(one), "Waymarks no longer knows a token Keystone keeps. Keystone cannot read your wiki, so chats recall nothing from it. Connecting again gives it a new one.");
  assert.match(refusedWords(two), /^Waymarks no longer knows 2 tokens Keystone keeps\. .*Wiki upkeep: lint cannot run\. Connecting again gives each a new one\.$/);
  assert.match(refusedSetupWords(one), /^Waymarks refused the token Keystone keeps for: Reading your wiki\. Paste an administrator's Waymarks token/);
  assert.match(refusedSetupWords(two), /for: Reading your wiki, Wiki upkeep: lint\. .* a new one for each/);
});

test("the screens read the route, and the home notice links to the setup", () => {
  const notice = readFileSync(new URL("../src/WaymarksNotice.tsx", import.meta.url), "utf8");
  assert.match(notice, /call\("GET", "\/api\/v1\/knowledge\/waymarks\/tokens"\)/);
  assert.match(notice, /to="\/scheduled\?wiki=connect"/);
  const fold = readFileSync(new URL("../src/WikiJobs.tsx", import.meta.url), "utf8");
  assert.match(fold, /readTokens\(\)\.catch/);
  assert.match(fold, /params\.get\("wiki"\) === "connect"/);
  assert.match(fold, /refused=\{refused\}/);
  const home = readFileSync(new URL("../src/Chat.tsx", import.meta.url), "utf8");
  assert.equal(home.match(/<WaymarksNotice \/>/g)?.length, 2);
});
