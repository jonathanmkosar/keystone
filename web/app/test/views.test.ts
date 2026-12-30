// The page's side of views (P15-04): what the menus draw, which screens are
// said to be off, and what hiding, moving, adding and taking away keep. A
// person on full sees exactly what the app drew before there were views.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { nameProblem, standingOf, switched } from "../src/adminViewRules.ts";
import { places } from "../src/places.ts";
import { sections } from "../src/settingsView.ts";
import { hasView, hiddenWith, leftOut, menuViews, offScreen, orderWith, placesFor, viewsFrom, type MyViews } from "../src/views.ts";

/** The view list of internal/views, as GET me/views gives it, read from the source so that the two cannot part. */
function shipped(): { id: string; label: string; parent?: string; screens: string[]; always: boolean; hidden: boolean }[] {
  const go = readFileSync(fileURLToPath(new URL("../../../internal/views/views.go", import.meta.url)), "utf8");
  const list = go.slice(go.indexOf("var list = []View{"), go.indexOf("// List returns"));
  return [...list.matchAll(/ID: "([^"]+)", Label: "([^"]+)"(, Always: true)?(?:, Parent: "([^"]+)")?,\s*(?:Screens:\s*\[\]string\{([^}]*)\})?/g)].map((m) => ({
    id: m[1]!,
    label: m[2]!,
    parent: m[4],
    screens: [...(m[5] ?? "").matchAll(/"([^"]+)"/g)].map((s) => s[1]!),
    always: m[3] !== undefined,
    hidden: false,
  }));
}

const all = shipped();
const full: MyViews = { set: "full", views: all, off: [] };
const simpleIds = ["chat", "projects", "artifacts", "settings.general"];
const simple: MyViews = { set: "simple", views: all.filter((v) => simpleIds.includes(v.id)), off: all.filter((v) => !simpleIds.includes(v.id)) };
const everyPath = ["/", "/chats", "/chats/abc", "/operations", "/nowhere", ...places.map((p) => p.to), "/projects/x", "/memory/pages/p1", "/settings", ...sections.flatMap((s) => [`/settings/${s.id}`, ...s.pages.map((p) => (p.leaves ? p.to : `/settings/${p.to}`))])];

test("the view list was read from the server's own", () => {
  assert.equal(all.length, 16);
  assert.ok(all.some((v) => v.id === "settings.connectors" && v.parent === "settings.general" && v.screens.length === 2));
});

test("a person on full, and one whose views are not read yet, see exactly what was drawn before", () => {
  for (const v of [undefined, full]) {
    assert.deepEqual(placesFor(places, v), places);
    for (const path of everyPath) {
      assert.equal(offScreen(v, path), undefined, path);
      assert.equal(leftOut(v, path), false, path);
    }
    for (const x of all) assert.equal(hasView(v, x.id), true);
  }
});

test("a person on simple sees only their places, and a screen outside them is said to be off", () => {
  assert.deepEqual(placesFor(places, simple).map((p) => p.to), ["/projects", "/artifacts"]);
  for (const path of ["/agents", "/scheduled", "/skills", "/skills/hooks", "/brief", "/brief/list", "/money", "/memory", "/memory/pages/p1", "/operations", "/settings/models", "/settings/approvals", "/settings/connectors", "/settings/connectors/google", "/settings/web-search", "/settings/usage", "/scheduled?wiki=connect"]) {
    assert.ok(offScreen(simple, path), path);
    assert.ok(leftOut(simple, path), path);
  }
  for (const path of ["/", "/chats", "/chats/abc", "/projects", "/projects/x", "/artifacts", "/settings", "/settings/profile", "/settings/appearance", "/settings/menus", "/settings/memory", "/nowhere"]) assert.equal(offScreen(simple, path), undefined, path);
  assert.equal(offScreen(simple, "/settings/web-search")?.label, "Connectors and web search");
  assert.equal(hasView(simple, "memory"), false);
  assert.equal(hasView(simple, "projects"), true);
});

test("a hidden view leaves the menu and keeps its screen; the person's order is the menu's", () => {
  const mine: MyViews = { ...full, views: [all.find((v) => v.id === "memory")!, ...all.filter((v) => v.id !== "memory").map((v) => (v.id === "projects" ? { ...v, hidden: true } : v))] };
  assert.deepEqual(placesFor(places, mine).map((p) => p.to), ["/memory", "/artifacts", "/agents", "/scheduled", "/skills", "/brief", "/money"]);
  assert.equal(offScreen(mine, "/projects"), undefined);
  assert.equal(hasView(mine, "projects"), true);
});

test("a place no view names stays, after the rest", () => {
  const more = [{ to: "/brand-new" }, ...places.map((p) => ({ to: p.to }))];
  assert.deepEqual(placesFor(more, simple).map((p) => p.to), ["/projects", "/artifacts", "/brand-new"]);
});

test("Menus lists what can be hidden, moves only the side menu's rows, and keeps ids", () => {
  const { side, settings } = menuViews(full);
  assert.deepEqual(side.map((v) => v.id), ["projects", "artifacts", "tasks", "scheduled", "skills", "brief", "money", "memory"]);
  assert.deepEqual(settings.map((v) => v.id), ["settings.models", "settings.approvals", "settings.connectors", "usage", "operations"]);
  assert.equal(orderWith(full, "projects", -1), null);
  assert.equal(orderWith(full, "memory", 1), null);
  assert.equal(orderWith(full, "usage", 1), null);
  assert.equal(orderWith(full, "artifacts", -1), "artifacts,projects,tasks,scheduled,skills,brief,money,memory");
  assert.equal(hiddenWith(full, "usage", true), "usage");
  const hid: MyViews = { ...full, views: all.map((v) => (v.id === "usage" ? { ...v, hidden: true } : v)) };
  assert.equal(hiddenWith(hid, "projects", true), "projects,usage");
  assert.equal(hiddenWith(hid, "usage", false), "");
});

test("an answer that is not one is refused, so everything stays drawn", () => {
  assert.equal(viewsFrom(undefined), null);
  assert.equal(viewsFrom({ set: "full", views: [{ id: "x" }], off: [] }), null);
  assert.deepEqual(viewsFrom({ set: "full", views: [{ id: "chat", label: "Chats", screens: ["/"], always: true }], off: [] }), {
    set: "full",
    views: [{ id: "chat", label: "Chats", parent: undefined, screens: ["/"], always: true, hidden: false }],
    off: [],
  });
});

test("the admin switches a view for one person with the fewest changes", () => {
  const none = { add: [], remove: [] };
  assert.deepEqual(switched(none, { id: "memory", in_set: false }, true), { add: "memory", remove: null });
  assert.deepEqual(switched(none, { id: "projects", in_set: true }, false), { add: null, remove: "projects" });
  assert.deepEqual(switched({ add: ["memory"], remove: [] }, { id: "memory", in_set: false }, false), { add: "", remove: null });
  assert.deepEqual(switched({ add: [], remove: ["projects", "usage"] }, { id: "projects", in_set: true }, true), { add: null, remove: "usage" });
  assert.deepEqual(switched({ add: ["memory"], remove: ["memory"] }, { id: "memory", in_set: false }, true), { add: null, remove: "" });
  assert.equal(standingOf({ add: ["memory"], remove: ["memory"] }, "memory"), "removed");
  assert.equal(standingOf({ add: ["memory"], remove: [] }, "memory"), "added");
  assert.equal(standingOf(none, "memory"), "set");
  assert.equal(nameProblem("family", ["full"]), "");
  assert.ok(nameProblem("Family", []) && nameProblem("full", ["full"]) && nameProblem("9lives", []));
});
