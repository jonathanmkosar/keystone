// Research the agent proposed in the middle of its reply (P8-08): the reply
// is drawn as it is, its steps and its words, and the research card stands
// in place of the card's own message, which is the reply's last words. Kept
// apart from the screens and with no imports, so Node's own test runner runs
// it as it is (test/proposedWords.test.ts, decision 0501).
// docs/architecture/research-mode.md, "Proposed in the middle of a reply",
// has the server.
//
// Provisional on the agent mockups (P1-05), as the card is.

/** The parts of a reply that ended with the card, without the card's own message: its last part, when that is words. */
export function withoutCardMessage<T extends { kind: string }>(parts: T[]): T[] {
  if (parts.length === 0 || parts[parts.length - 1].kind !== "text") return parts;
  return parts.slice(0, -1);
}

/** How a propose_research step reads once answered, from the server's words (internal/turn/proposeresearch.go): the card asks, so nothing failed. Empty for words that are not its. */
export function proposalLabel(result: string): string {
  if (/^Not run by itself: research/.test(result)) return "on the card";
  if (/^Research (cannot|could not) be proposed|^Research was already proposed|chose Just answer on the research card/.test(result)) return "not proposed";
  return "";
}
