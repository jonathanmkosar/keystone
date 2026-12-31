// A copy of a whole memory (P28-01): how a sealed one is known, what is
// sent, and the words of the card.

import { test } from "node:test";
import assert from "node:assert/strict";
import { base64, copyWords, passphraseWrong, savedName, sealedStart } from "../src/copyWords.ts";

test("a sealed copy is known by how it starts", () => {
  assert.equal(sealedStart(new TextEncoder().encode("KSB1rest")), true);
  assert.equal(sealedStart(new TextEncoder().encode("PK34")), false);
  assert.equal(sealedStart(new Uint8Array()), false);
});

test("a file is sent whole, however long", () => {
  const bytes = new Uint8Array(100_000).map((_, i) => i % 251);
  assert.deepEqual(new Uint8Array(Buffer.from(base64(bytes), "base64")), bytes);
});

test("the file keeps the server's name", () => {
  assert.equal(savedName("attachment; filename=keystone-memory-2026-12-30.ksmem", true), "keystone-memory-2026-12-30.ksmem");
  assert.equal(savedName(null, true), "keystone-memory.ksmem");
  assert.equal(savedName('attachment; filename="../x"', false), "keystone-memory.mem.zip");
});

test("a short passphrase says so, and the card says one short line", () => {
  assert.equal(passphraseWrong("wet sand"), "At least 12 characters.");
  assert.equal(passphraseWrong("wet sand and gulls"), "");
  assert.ok(copyWords.short.length <= 60);
});
