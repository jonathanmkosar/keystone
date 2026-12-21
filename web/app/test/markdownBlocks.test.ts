// The block reader (markdownBlocks.ts): a table right under a paragraph's
// line is a table, as GitHub reads it.

import assert from "node:assert/strict";
import { test } from "node:test";
import { parse } from "../src/markdownBlocks.ts";

test("a table right under a bold line, with no blank line between, is a table", () => {
  const got = parse("**Harbour — 95.10 vs 13.30**\n| Boat | Pts |\n|---|---|\n| Gull | 19.0 |\n| Tern | 7.1 |\n\nAfter it.");
  assert.deepEqual(got, [
    { kind: "p", text: "**Harbour — 95.10 vs 13.30**" },
    { kind: "table", head: ["Boat", "Pts"], rows: [["Gull", "19.0"], ["Tern", "7.1"]] },
    { kind: "p", text: "After it." },
  ]);
});

test("a table after a blank line is read as before", () => {
  const got = parse("Lead in.\n\n| A | B |\n| :-- | --: |\n| 1 | 2 |");
  assert.equal(got[1].kind, "table");
});

test("a line with a bar and no divider under it stays in the paragraph", () => {
  assert.deepEqual(parse("one | two\nthree"), [{ kind: "p", text: "one | two\nthree" }]);
});
