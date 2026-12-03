// The proof of P10-14, for what the side menu and the Recents screen work
// out: the recents limit and its setting, what is in Pinned, the first-name
// initial, the kinds, the "New · 14 minutes ago" line, unread, the opening
// lines of a last reply, and the Recents views; and, for decision 1015,
// the sub-agents' chats under the chat that started them, which folds are
// open, and the count on the Agents row. Invented chats only.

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
  parentIn,
  pinnedOf,
  recentsDefault,
  recentsKey,
  recentsLimit,
  recentsOf,
  rowLine,
  runningCount,
  runningWords,
  subagentPrefix,
  subagentsWords,
  toggled,
  tuckSubagents,
  tuckedTitle,
  viewFilters,
  viewOf,
  withOpen,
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

// Decision 1015: sub-agents tucked under their chat.

const ids = (list: readonly { id: string }[] | undefined) => (list ?? []).map((c) => c.id);

test("a sub-agent's chat is under the chat that started it, not a row of its own", () => {
  const chats = [
    chat("brief"),
    chat("rebates", { parent_chat_id: "heat", created: "2026-12-03T10:00:02Z" }),
    chat("quotes", { parent_chat_id: "heat", created: "2026-12-03T10:00:01Z" }),
    chat("heat"),
    chat("fuel", { parent_chat_id: "heat", created: "2026-12-03T10:00:03Z" }),
    chat("boiler"),
  ];
  const { top, under } = tuckSubagents(chats);
  assert.deepEqual(ids(top), ["brief", "heat", "boiler"], "the rows keep the list's order");
  assert.deepEqual([...under.keys()], ["heat"]);
  assert.deepEqual(ids(under.get("heat")), ["quotes", "rebates", "fuel"], "the one started first is at the top");
  // Recents is made from the rows, so the limit counts rows and not what is under them.
  const r = recentsOf(top, 2);
  assert.deepEqual(ids(r.chats), ["brief", "heat"]);
  assert.equal(r.more, true, "boiler is past the limit");
  assert.equal(recentsOf(top, 3).more, false, "three rows fit in three, whatever is under them");
});

test("a pinned sub-agent's chat is under its parent too, and a pinned parent keeps its sub-agents in Pinned", () => {
  const chats = [chat("heat", { starred: true }), chat("quotes", { parent_chat_id: "heat" }), chat("trip"), chat("hotels", { parent_chat_id: "trip", starred: true })];
  const { top, under } = tuckSubagents(chats);
  assert.deepEqual(ids(pinnedOf(top, []).chats), ["heat"]);
  assert.deepEqual(ids(recentsOf(top, 10).chats), ["trip"]);
  assert.deepEqual(ids(under.get("heat")), ["quotes"]);
  assert.deepEqual(ids(under.get("trip")), ["hotels"], "pinned, and still under its parent");
});

test("a sub-agent's chat whose parent is not in the list stays a row of its own", () => {
  // Deleted, or past what the server lists: the parent is not there at all.
  const gone = tuckSubagents([chat("quotes", { parent_chat_id: "heat" }), chat("boiler")]);
  assert.deepEqual(ids(gone.top), ["quotes", "boiler"]);
  assert.equal(gone.under.size, 0);
  // Archived: the page still holds it for a moment after the row menu archived it.
  const archived = tuckSubagents([chat("heat", { archived: true }), chat("quotes", { parent_chat_id: "heat" })]);
  assert.deepEqual(ids(archived.top), ["heat", "quotes"]);
  assert.equal(archived.under.size, 0);
  assert.deepEqual(ids(recentsOf(archived.top, 10).chats), ["quotes"], "the archived parent is in neither group, its sub-agent is a recent");
  // An archived sub-agent's chat is not shown under its parent, nor anywhere.
  const put = tuckSubagents([chat("heat"), chat("quotes", { parent_chat_id: "heat", archived: true }), chat("fuel", { parent_chat_id: "heat" })]);
  assert.deepEqual(ids(put.under.get("heat")), ["fuel"]);
  assert.deepEqual(ids(recentsOf(put.top, 10).chats), ["heat"]);
});

test("only one level is drawn, and a chat that names itself or goes in a ring is a row of its own", () => {
  // deep's parent is itself under another chat: deep would be two folds down.
  const two = tuckSubagents([chat("heat"), chat("quotes", { parent_chat_id: "heat" }), chat("deep", { parent_chat_id: "quotes" })]);
  assert.deepEqual(ids(two.top), ["heat", "deep"]);
  assert.deepEqual(ids(two.under.get("heat")), ["quotes"]);
  assert.equal(two.under.has("quotes"), false);
  const self = tuckSubagents([chat("a", { parent_chat_id: "a" })]);
  assert.deepEqual(ids(self.top), ["a"]);
  const ring = tuckSubagents([chat("a", { parent_chat_id: "b" }), chat("b", { parent_chat_id: "a" })]);
  assert.deepEqual(ids(ring.top), ["a", "b"], "neither is hidden under the other");
  assert.equal(ring.under.size, 0);
  // Every chat is in exactly one place.
  const chats = [chat("heat"), chat("quotes", { parent_chat_id: "heat" }), chat("deep", { parent_chat_id: "quotes" }), chat("lost", { parent_chat_id: "nowhere" })];
  const all = tuckSubagents(chats);
  assert.deepEqual([...ids(all.top), ...[...all.under.values()].flatMap(ids)].sort(), ids(chats).sort());
});

test("sub-agents' chats with no time of making keep the list's order", () => {
  const { under } = tuckSubagents([chat("heat"), chat("b", { parent_chat_id: "heat" }), chat("a", { parent_chat_id: "heat", created: "not a time" })]);
  assert.deepEqual(ids(under.get("heat")), ["b", "a"]);
});

test("the open chat's parent is found, and its fold opens and turns over", () => {
  const { under } = tuckSubagents([chat("heat"), chat("quotes", { parent_chat_id: "heat" }), chat("boiler")]);
  assert.equal(parentIn(under, "quotes"), "heat");
  assert.equal(parentIn(under, "heat"), undefined, "the parent itself has none");
  assert.equal(parentIn(under, "boiler"), undefined);
  assert.equal(parentIn(under, undefined), undefined, "no chat is open");

  const none: ReadonlySet<string> = new Set();
  const opened = withOpen(none, "heat");
  assert.deepEqual([...opened], ["heat"]);
  assert.equal(none.size, 0, "the set given is not changed");
  assert.equal(withOpen(opened, "heat"), opened, "open already: the same set, so nothing is drawn again");
  const closed = toggled(opened, "heat");
  assert.deepEqual([...closed], []);
  assert.deepEqual([...opened], ["heat"], "the set given is not changed");
  assert.deepEqual([...toggled(closed, "heat")], ["heat"]);
  assert.deepEqual([...toggled(opened, "trip")].sort(), ["heat", "trip"], "one fold does not close another");
});

test("the count button's words, and a sub-agent's name under its parent", () => {
  assert.equal(subagentsWords(1), "1 sub-agent in this chat");
  assert.equal(subagentsWords(3), "3 sub-agents in this chat");
  assert.equal(tuckedTitle("Sub-agent: Installer quotes"), "Installer quotes");
  assert.equal(tuckedTitle("Installer quotes"), "Installer quotes", "a title the person changed is shown as it is");
  assert.equal(tuckedTitle("Sub-agent: "), "Sub-agent: ", "never an empty name");
  assert.equal(tuckedTitle("New chat"), "New chat");
  // The words taken off are the ones the server puts on.
  const tool = readFileSync(new URL("../../../internal/subagents/tool.go", import.meta.url), "utf8");
  assert.ok(tool.includes(`const workTitlePrefix = ${JSON.stringify(subagentPrefix)}`), "internal/subagents/tool.go names a sub-agent's chat with the same words");
});

test("the Agents row counts the runs at work and the sub-agents that have not ended, and says nothing for none", () => {
  assert.equal(runningCount({ working: 1, subagents: 0 }), 1);
  assert.equal(runningCount({ working: 2, subagents: 3 }), 5);
  assert.equal(runningCount({ working: 0, subagents: 0 }), 0);
  assert.equal(runningCount({ working: 1 }), 1, "a server that names no sub-agents");
  assert.equal(runningCount(undefined), 0);
  assert.equal(runningCount({ working: -2, subagents: Number.NaN }), 0);
  assert.equal(runningCount({ working: "4", subagents: 1.9 }), 1, "only a number counts, and a whole one");
  assert.equal(runningWords(0), "");
  assert.equal(runningWords(-1), "");
  assert.equal(runningWords(1), "1 running");
  assert.equal(runningWords(12), "12 running");
});
