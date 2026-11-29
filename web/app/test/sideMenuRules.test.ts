// The proof of P10-14, for what the side menu and the Recents screen work
// out: the recents limit and its setting, what is in Pinned, the first-name
// initial, the kinds, the "New · 14 minutes ago" line, unread, the opening
// lines of a last reply, and the Recents views. Invented chats only.

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import {
  ago,
  firstInitial,
  isUnread,
  kindOf,
  markSeen,
  openingLines,
  pinnedOf,
  recentsDefault,
  recentsKey,
  recentsLimit,
  recentsOf,
  rowLine,
  viewFilters,
  viewOf,
  type ListedChat,
} from "../src/sideMenuRules.ts";

function chat(id: string, over: Partial<ListedChat> = {}): ListedChat {
  return { id, title: `Chat ${id}`, starred: false, active: "2026-11-29T12:00:00Z", ...over };
}

test("the setting is in settings/interface.json, a person's whole number, 10 by default", () => {
  const file = JSON.parse(readFileSync(new URL("../../../settings/interface.json", import.meta.url), "utf8")) as { settings: { key: string; type: string; default: string; scope: string }[] };
  const s = file.settings.find((x) => x.key === recentsKey);
  assert.ok(s, "interface.sidebar_recents is declared");
  assert.equal(s.type, "int");
  assert.equal(s.scope, "tenant", "each person sets their own");
  assert.equal(Number(s.default), recentsDefault);
  assert.equal(recentsDefault, 10);
});

test("the recents limit is read from the setting, kept between 0 and 50", () => {
  const set = (value: string) => [{ key: "appearance.theme", value: "dark" }, { key: recentsKey, value }];
  assert.equal(recentsLimit([]), 10, "no setting gives the default");
  assert.equal(recentsLimit(set("4")), 4);
  assert.equal(recentsLimit(set(" 12 ")), 12);
  assert.equal(recentsLimit(set("0")), 0);
  assert.equal(recentsLimit(set("500")), 50);
  assert.equal(recentsLimit(set("-3")), 0);
  for (const bad of ["", "ten", "2.5", "1e3"]) assert.equal(recentsLimit(set(bad)), 10, bad);
});

test("Recents lists at most the limit, leaves out pinned and archived chats, and says when there are more", () => {
  const chats = [chat("a"), chat("b", { starred: true }), chat("c"), chat("d", { archived: true }), chat("e"), chat("f")];
  const r = recentsOf(chats, 3);
  assert.deepEqual(
    r.chats.map((c) => c.id),
    ["a", "c", "e"],
  );
  assert.equal(r.more, true, "f is past the limit");
  assert.equal(recentsOf(chats, 4).more, false, "all four fit");
  assert.equal(recentsOf(chats, 4, true).more, true, "the server has more");
  assert.deepEqual(recentsOf(chats, 0).chats, []);
  // Ten by default: twelve chats show ten.
  const twelve = Array.from({ length: 12 }, (_, i) => chat(String(i)));
  assert.equal(recentsOf(twelve, recentsDefault).chats.length, 10);
});

test("Pinned holds the pinned projects and the pinned chats, never an archived one", () => {
  const chats = [chat("a", { starred: true }), chat("b"), chat("c", { starred: true, archived: true }), chat("d", { starred: true })];
  const projects = [
    { id: "p1", name: "Garden plans", pinned: true },
    { id: "p2", name: "Recipes" },
    { id: "p3", name: "Old trip", pinned: true, archived: true },
  ];
  const p = pinnedOf(chats, projects);
  assert.deepEqual(
    p.projects.map((x) => x.id),
    ["p1"],
  );
  assert.deepEqual(
    p.chats.map((x) => x.id),
    ["a", "d"],
    "in the list's order, newest first",
  );
  assert.deepEqual(pinnedOf([chat("x")], [{ id: "p", name: "Plain" }]), { projects: [], chats: [] });
});

test("the initial is the first letter of the first name", () => {
  assert.equal(firstInitial("Test Person One"), "T");
  assert.equal(firstInitial("  avery quill "), "A");
  assert.equal(firstInitial("Émile Okafor"), "É");
  assert.equal(firstInitial("\"Bo\" Lindqvist"), "B", "a mark before the name is passed over");
  assert.equal(firstInitial("Østen"), "Ø");
  assert.equal(firstInitial(""), "?");
  assert.equal(firstInitial("   "), "?");
  assert.equal(firstInitial("— —"), "—", "a name with no letter gives its first character");
});

test("a chat's kind: a run first, then a sub-agent's, then a project's, else a chat", () => {
  assert.equal(kindOf(undefined), "chat");
  assert.equal(kindOf({}), "chat");
  assert.equal(kindOf({ project: { id: "p", name: "Garden plans" } }), "project");
  assert.equal(kindOf({ subagent: true }), "subagent");
  assert.equal(kindOf({ task: true, project: { id: "p", name: "Garden plans" } }), "task");
});

test("the line under a title says when, and New while it is unread", () => {
  const now = new Date(2026, 10, 29, 15, 0, 0);
  const at = (d: Date) => d.toISOString();
  assert.equal(ago(at(new Date(2026, 10, 29, 14, 59, 40)), now), "Just now");
  assert.equal(ago(at(new Date(2026, 10, 29, 15, 0, 30)), now), "Just now", "a clock a little ahead");
  assert.equal(ago(at(new Date(2026, 10, 29, 14, 59, 0)), now), "1 minute ago");
  assert.equal(ago(at(new Date(2026, 10, 29, 14, 46, 0)), now), "14 minutes ago");
  assert.equal(ago(at(new Date(2026, 10, 29, 12, 0, 0)), now), "3 hours ago");
  assert.equal(ago(at(new Date(2026, 10, 29, 13, 59, 0)), now), "1 hour ago");
  assert.equal(ago(at(new Date(2026, 10, 28, 23, 30, 0)), now), "Yesterday");
  assert.equal(ago(at(new Date(2026, 10, 25, 9, 0, 0)), now), "4 days ago");
  assert.equal(ago(at(new Date(2026, 10, 3, 9, 0, 0)), now), "Nov 3");
  assert.equal(ago(at(new Date(2025, 11, 31, 9, 0, 0)), now), "Dec 31, 2025");
  assert.equal(ago("not a time", now), "");
  assert.equal(rowLine(at(new Date(2026, 10, 29, 14, 46, 0)), true, now), "New · 14 minutes ago");
  assert.equal(rowLine(at(new Date(2026, 10, 28, 9, 0, 0)), false, now), "Yesterday");
});

test("unread: a message later than the one seen, or than when this browser started keeping track", () => {
  const since = "2026-11-29T10:00:00Z";
  const c = { id: "a", active: "2026-11-29T11:00:00Z" };
  assert.equal(isUnread(c, {}, since), true, "a reply after the browser started keeping track");
  assert.equal(isUnread({ id: "b", active: "2026-11-29T09:00:00Z" }, {}, since), false, "nothing is lit the first time");
  assert.equal(isUnread(c, { a: "2026-11-29T11:00:00Z" }, since), false, "seen up to its last message");
  assert.equal(isUnread(c, { a: "2026-11-29T10:30:00Z" }, since), true, "a reply after it was last open");
  assert.equal(isUnread({ id: "c", active: "garbled" }, {}, since), false);
});

test("seen keeps the chats seen last, at most so many", () => {
  let seen = {};
  for (const id of ["a", "b", "c", "d"]) seen = markSeen(seen, id, "2026-11-29T11:00:00Z", 3);
  assert.deepEqual(Object.keys(seen), ["b", "c", "d"]);
  seen = markSeen(seen, "b", "2026-11-29T12:00:00Z", 3);
  assert.deepEqual(Object.keys(seen), ["c", "d", "b"], "seeing it again makes it the latest");
  const same = markSeen(seen, "b", "2026-11-29T12:00:00Z", 3);
  assert.equal(same, seen, "nothing new, nothing written");
});

test("the card shows the opening lines of the last reply, plain and cut short", () => {
  const messages = [
    { role: "user", blocks: [{ type: "text", text: "Plan the garden beds." }] },
    { role: "assistant", blocks: [{ type: "text", text: "An earlier reply." }] },
    { role: "user", blocks: [{ type: "text", text: "And the paths?" }] },
    {
      role: "assistant",
      blocks: [
        { type: "thinking", text: "Not shown." },
        { type: "text", text: "## Paths\n\n**Gravel** suits the [north bed](https://example.com/n) best.\n\n```\ncode is left out\n```\n- Keep them *wide*." },
      ],
    },
  ];
  assert.equal(openingLines(messages), "Paths Gravel suits the north bed best. Keep them wide.");
  assert.equal(openingLines(messages, 20), "Paths Gravel suits…");
  assert.equal(openingLines([{ role: "user", blocks: [{ type: "text", text: "Only mine." }] }]), "", "no reply yet");
  assert.equal(
    openingLines([
      { role: "assistant", blocks: [{ type: "text", text: "Kept." }] },
      { role: "assistant", blocks: [{ type: "tool_call" }] },
    ]),
    "Kept.",
    "a reply with no text is passed over",
  );
});

test("the Recents views: All, Pinned and Archived, as the table's filters", () => {
  assert.equal(viewOf(null), "all");
  assert.equal(viewOf("pinned"), "pinned");
  assert.equal(viewOf("archived"), "archived");
  assert.equal(viewOf("everything"), "all");
  assert.deepEqual(viewFilters("all", ["project"]), ["project"]);
  assert.deepEqual(viewFilters("pinned", ["project"]), ["project", "starred"]);
  assert.deepEqual(viewFilters("pinned", ["starred"]), ["starred"], "never asked twice");
  assert.deepEqual(viewFilters("archived", []), ["archived"]);
  assert.deepEqual(viewFilters("all", ["archived", "task"]), ["task"], "All never shows the archived");
});
