// Research the agent proposed in the middle of its reply (P8-08): the card
// stands in place of the card's message, and the step's words. Run by Node's
// own test runner (`npm test` in web/app, decision 0501).

import assert from "node:assert/strict";
import { test } from "node:test";
import { proposalLabel, withoutCardMessage } from "../src/proposedWords.ts";

test("the card's message, the reply's last words, gives way to the card", () => {
  const parts = [
    { kind: "text", text: "Two searches found part of the timetable." },
    { kind: "steps", steps: [] },
    { kind: "text", text: "Research proposed: this question needs more sources than a few searches give." },
  ];
  assert.deepEqual(withoutCardMessage(parts), parts.slice(0, 2));
});

test("a reply that does not end in words keeps every part", () => {
  const parts = [{ kind: "text" }, { kind: "steps" }];
  assert.deepEqual(withoutCardMessage(parts), parts);
  assert.deepEqual(withoutCardMessage([]), []);
});

test("a propose_research step reads as on the card, or not proposed, and never as failed", () => {
  assert.equal(proposalLabel("Not run by itself: research on this question is proposed to the person on a card in the chat."), "on the card");
  assert.equal(proposalLabel("Research cannot be proposed here: no one can answer its card in this chat."), "not proposed");
  assert.equal(proposalLabel("Research could not be proposed: too many research tasks are open."), "not proposed");
  assert.equal(proposalLabel("Research was already proposed in this reply, so this call made no second card."), "not proposed");
  assert.equal(proposalLabel("The person chose Just answer on the research card, so research is not proposed again in this reply."), "not proposed");
  assert.equal(proposalLabel("The tool broke while it ran."), "");
});
