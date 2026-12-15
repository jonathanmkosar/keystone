// Archiving chats and pinning projects (P10-13): the calls in
// src/archiveCalls.ts, run against a stubbed fetch, so each is seen to ask
// the route and the body the contract names (docs/plan/SPEC-menus-and-
// settings.md) and to read the answer as the screens need it. No server is
// reached. Every chat and project here is invented.
// Run by Node's own test runner (`npm test` in web/app, decision 0501).

import assert from "node:assert/strict";
import { registerHooks } from "node:module";
import { test } from "node:test";

// The app's own files import each other without an ending, as Vite takes
// them. Node needs the ending, so a relative import with none is given .ts.
registerHooks({
  resolve(specifier, context, next) {
    if ((specifier.startsWith("./") || specifier.startsWith("../")) && !/\.[a-z]+$/i.test(specifier)) {
      return next(specifier + ".ts", context);
    }
    return next(specifier, context);
  },
});

const { archiveChat, isArchived, isPinnedProject, listArchivedChats, pinProject } = await import("../src/archiveCalls.ts");
const { ApiError } = await import("../src/api.ts");

type Asked = { url: string; method: string; body: unknown };

/** Stubs fetch with one answer and keeps what was asked. */
function stub(status: number, answer: unknown): Asked[] {
  const asked: Asked[] = [];
  globalThis.fetch = (async (url: string | URL | Request, init?: RequestInit) => {
    asked.push({ url: String(url), method: init?.method ?? "GET", body: init?.body === undefined ? undefined : JSON.parse(String(init.body)) });
    return new Response(answer === undefined ? null : JSON.stringify(answer), {
      status,
      headers: answer === undefined ? {} : { "Content-Type": "application/json" },
    });
  }) as typeof fetch;
  return asked;
}

const kiln = { id: "c0ffee00c0ffee00", title: "Kiln firing", starred: true, created: "2026-11-29T09:00:00.000Z", active: "2026-11-29T09:05:00.000Z", busy: false };

test("a chat is archived only when the server says so; a server before P10-13 never does", () => {
  assert.equal(isArchived({ ...kiln, archived: true } as typeof kiln), true);
  assert.equal(isArchived({ ...kiln, archived: false } as typeof kiln), false);
  assert.equal(isArchived(kiln), false, "no archived field at all");
  assert.equal(isArchived({ ...kiln, archived: "true" } as unknown as typeof kiln), false, "only the boolean counts");
});

test("a project is pinned only when the server says so", () => {
  assert.equal(isPinnedProject({ id: "p1", name: "Allotment plans", pinned: true }), true);
  assert.equal(isPinnedProject({ id: "p1", name: "Allotment plans", pinned: false }), false);
  assert.equal(isPinnedProject({ id: "p1", name: "Allotment plans" }), false);
  assert.equal(isPinnedProject({ pinned: 1 }), false);
});

test("archiving a chat patches it with archived and returns the chat", async () => {
  const asked = stub(200, { ...kiln, archived: true });
  const got = await archiveChat(kiln.id, true);
  assert.deepEqual(asked, [{ url: `/api/v1/chats/${kiln.id}`, method: "PATCH", body: { archived: true } }]);
  assert.equal(isArchived(got), true);
  assert.equal(got.starred, true, "the star is kept");

  const back = stub(200, { ...kiln, archived: false });
  await archiveChat(kiln.id, false);
  assert.deepEqual(back[0].body, { archived: false });
});

test("an id is put in the path safely", async () => {
  const asked = stub(200, kiln);
  await archiveChat("a/b c", true);
  assert.equal(asked[0].url, "/api/v1/chats/a%2Fb%20c");
  const pinned = stub(200, { project: {} });
  await pinProject("p/1", true);
  assert.equal(pinned[0].url, "/api/v1/projects/p%2F1");
});

test("a refused archive throws the server's words", async () => {
  stub(404, { error: "there is no such chat", code: "not_found", request_id: "r1" });
  await assert.rejects(archiveChat(kiln.id, true), (e: unknown) => e instanceof ApiError && e.kind === "missing" && e.said === "there is no such chat");
});

test("pinning a project patches it with pinned", async () => {
  const asked = stub(200, { project: { id: "p1", name: "Allotment plans", pinned: true } });
  assert.equal(await pinProject("p1", true), undefined);
  assert.deepEqual(asked, [{ url: "/api/v1/projects/p1", method: "PATCH", body: { pinned: true } }]);
});

test("pinning an archived project throws the server's sentence", async () => {
  const sentence = "an archived project cannot be pinned; bring it back from the archive first";
  stub(400, { error: sentence, code: "invalid", request_id: "r2" });
  await assert.rejects(pinProject("p1", true), (e: unknown) => e instanceof ApiError && e.status === 400 && e.said === sentence);
});

test("the archived chats are asked with archived=only, and read with more", async () => {
  const asked = stub(200, { chats: [{ ...kiln, archived: true }], more: true });
  const got = await listArchivedChats();
  assert.deepEqual(asked, [{ url: "/api/v1/chats?archived=only", method: "GET", body: undefined }]);
  assert.equal(got.chats.length, 1);
  assert.equal(got.more, true);
});

test("an answer without chats reads as none, and more only when it is true", async () => {
  stub(200, {});
  assert.deepEqual(await listArchivedChats(), { chats: [], more: false });
  stub(200, { chats: "none", more: "yes" });
  assert.deepEqual(await listArchivedChats(), { chats: [], more: false });
});
