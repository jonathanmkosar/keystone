// The proof of P10-18, for the screen's side: every setting of the registry
// is in exactly one section, everyday or advanced as the registry says; the
// search finds a setting by its name, its description, its section or its
// key, Advanced and install-wide included, and lights what it found; What
// you changed lists exactly the person's own settings that differ from
// their defaults; and an old address goes to the section that holds it. It
// reads the real settings/*.json, as the route does, so a setting another
// lane adds is held to the same. Run by Node's own test runner (`npm test`
// in web/app, and the `settings at a glance` check in tools/verify).

import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import { pageScreens, sectionScreens } from "../src/settingsHome.ts";
import {
  backOf,
  changedCounts,
  changedSettings,
  changeOf,
  crumbOf,
  drawnApart,
  generalTarget,
  headingOf,
  hitCounts,
  hitLine,
  isChanged,
  marked,
  matchesAll,
  placeOf,
  previewOf,
  searchSettings,
  sectionById,
  sectionGroups,
  sectionOf,
  sectionOfScreen,
  sections,
  sectionsIn,
  sectionView,
  tierOf,
  titleOf,
  wordsOf,
  type Entry,
  type SectionId,
} from "../src/settingsView.ts";

type InFile = { key: string; title?: string; summary?: string; type: string; default: string; options?: string[]; scope: string; description: string; tier?: string };

/** The registry as GET /api/v1/settings gives it to a person who has changed nothing. */
function registry(): Entry[] {
  const dir = fileURLToPath(new URL("../../../settings/", import.meta.url));
  const all: Entry[] = [];
  for (const name of readdirSync(dir).filter((n) => n.endsWith(".json")).sort()) {
    const file = JSON.parse(readFileSync(dir + name, "utf8")) as { settings: InFile[] };
    for (const s of file.settings) {
      all.push({ ...s, options: s.options ?? [], value: s.default, overridden: false, changeable: s.scope === "tenant", tier: s.tier === "everyday" ? "everyday" : "advanced" });
    }
  }
  return all;
}

const reg = registry();
const ids = sections.map((s) => s.id);

function entry(over: Partial<Entry>): Entry {
  return { key: "a.b_c", title: "A thing", summary: "What it does.", description: "What it does. More words here.", type: "int", default: "3", options: [], scope: "tenant", value: "3", overridden: false, changeable: true, tier: "advanced", ...over };
}

test("about ten sections in the four groups of the owner's map, in order", () => {
  assert.deepEqual(sectionGroups, ["You", "Chats", "Agents", "Activity"]);
  assert.deepEqual(
    sectionGroups.map((g) => [g, sectionsIn(g).map((s) => s.name)]),
    [
      ["You", ["Profile", "Appearance"]],
      ["Chats", ["Chats and styles", "Approvals", "Models and thinking", "Memory and knowledge"]],
      ["Agents", ["Tools and research", "Scheduled tasks", "Connectors and web search"]],
      ["Activity", ["Morning brief and notices", "Money", "Usage and operations", "System and limits"]],
    ],
  );
  assert.deepEqual(ids, [...sectionScreens], "each section is a route of Settings (settingsHome.ts)");
  for (const s of sections) assert.ok(s.note.endsWith(".") && s.note.length < 140, `${s.name} has one line under its name`);
});

test("every page of its own is opened from one section, and every page route has one", () => {
  const inSections = sections.flatMap((s) => s.pages.filter((p) => !p.leaves).map((p) => p.to));
  assert.deepEqual([...inSections].sort(), [...pageScreens].sort());
  assert.equal(new Set(inSections).size, inSections.length, "no page is in two sections");
  for (const p of pageScreens) assert.notEqual(sectionOfScreen(p), "", `${p} is lit under a section`);
  assert.equal(sectionOfScreen("models"), "thinking");
  assert.equal(sectionOfScreen("styles"), "chats");
  assert.equal(sectionOfScreen("connectors"), "connections");
  assert.equal(sectionOfScreen("usage"), "activity");
  assert.equal(sectionOfScreen("chats"), "chats");
  assert.equal(sectionOfScreen("changed"), "");
  assert.equal(sectionOfScreen(""), "");
  assert.deepEqual(backOf("models"), { to: "/settings/thinking", label: "Models and thinking" });
  assert.deepEqual(backOf("chats"), { to: "/settings", label: "Settings" });
  assert.deepEqual(backOf("changed"), { to: "/settings", label: "Settings" });
  for (const s of sections) for (const p of s.pages.filter((p) => p.leaves)) assert.ok(p.to.startsWith("/"), `${p.label} leaves for a page of the app`);
});

test("every setting is in exactly one place: a person's own in its section, the rest under Set for the whole install", () => {
  const seen = new Map<string, number>();
  for (const id of ids) {
    const v = sectionView(reg, id);
    for (const s of [...v.everyday, ...v.advanced.flatMap((g) => g.settings), ...v.install.flatMap((g) => g.settings)]) {
      seen.set(s.key, (seen.get(s.key) ?? 0) + 1);
      assert.equal(placeOf(s), id, `${s.key} is drawn where placeOf says`);
    }
    assert.equal(v.advancedCount, v.advanced.flatMap((g) => g.settings).length);
    if (id !== "system") assert.equal(v.installCount, 0, "only System and limits lists the install's settings");
  }
  const listed = reg.filter((s) => !drawnApart.includes(s.key));
  assert.equal(seen.size, listed.length, "every setting but those a section draws its own way is listed");
  assert.ok([...seen.values()].every((n) => n === 1), "no setting is listed twice");
  assert.deepEqual(drawnApart, ["appearance.theme", "views.hidden", "views.order"], "only the theme, as Appearance's tiles, and the menus, as the Menus page, are drawn apart");
  const system = sectionView(reg, "system");
  assert.equal(system.installCount, reg.filter((s) => !s.changeable).length, "every setting a person cannot change is shown as information in System and limits");
});

test("a setting's section follows its heading, so a new key under a known prefix lands with its neighbours", () => {
  const want: [string, SectionId][] = [
    ["chats.default_model", "thinking"],
    ["chats.turn_thinking_tokens", "thinking"],
    ["routing.fallback_models", "thinking"],
    ["uploads.image_max_edge_local", "thinking"],
    ["uploads.image_max_edge_hosted", "thinking"],
    ["uploads.image_quality", "thinking"],
    ["uploads.image_withheld_note", "chats"],
    ["styles.default", "chats"],
    ["voice.language", "chats"],
    ["visuals.draw", "chats"],
    ["interface.wait_style", "chats"],
    ["interface.suggestions_show", "chats"],
    ["interface.suggestions_max", "chats"],
    ["chats.compact", "chats"],
    ["interface.sidebar_recents", "appearance"],
    ["location.share", "profile"],
    ["agents.approval_timeout", "approvals"],
    ["agents.mandate", "approvals"],
    ["agents.mandate_money_words", "approvals"],
    ["agents.step_review", "approvals"],
    ["agents.step_review_timeout", "approvals"],
    ["knowledge.memory", "memory"],
    ["projects.max_files", "memory"],
    ["agents.wiki_lint_on", "memory"],
    ["agents.paused", "tools"],
    ["research.suggest", "tools"],
    ["agents.time_zone", "schedules"],
    ["weather.units", "connections"],
    ["money.hosted_models", "money"],
    ["usage.report_period", "activity"],
    ["operations.jobs_shown", "activity"],
    ["server.address", "system"],
    ["zebra_crossing.wait", "system"],
  ];
  for (const [key, section] of want) assert.equal(sectionOf(key), section, `${key} is in ${section}`);
  assert.equal(sectionOf("agents.task_something_new"), sectionOf("agents.task_budget_usd"));
});

test("only a handful of each section's settings are everyday, and they are the ones an owner changes", () => {
  const everyday = Object.fromEntries(ids.map((id) => [id, sectionView(reg, id).everyday.map((s) => s.key).sort()]));
  for (const id of ids) assert.ok(everyday[id]!.length <= 8, `${id} has ${everyday[id]!.length} everyday settings; a handful is the point`);
  assert.deepEqual(everyday, {
    profile: ["location.share"],
    appearance: ["interface.find_shortcut", "interface.sidebar_recents"],
    chats: ["chats.message_while_working", "chats.title_auto", "interface.suggestions_show", "interface.wait_style", "styles.default", "visuals.draw", "voice.dictation", "voice.language"],
    approvals: ["agents.approval_timeout", "agents.mandate", "agents.step_review"],
    thinking: ["chats.default_model", "uploads.image_max_edge_hosted", "uploads.image_max_edge_local"],
    memory: ["fixes.on", "knowledge.facts_replace", "knowledge.memory", "knowledge.recall", "knowledge.recall_meaning"],
    tools: ["agents.paused", "agents.research_budget_ask", "agents.skill_offers", "agents.tools_enabled", "research.suggest"],
    schedules: ["agents.schedule_budget_usd", "agents.schedules_paused", "agents.time_zone"],
    connections: ["agents.mail_private", "weather.home", "weather.units"],
    brief: ["brief.from_chats", "brief.on", "brief.time", "notify.on", "notify.quiet_hours", "signals.on"],
    money: ["money.hosted_models", "money.read_every"],
    activity: ["usage.report_period"],
    system: [],
  });
  // Every everyday setting is the person's own; the registry refuses any other.
  for (const s of reg.filter((s) => s.tier === "everyday")) assert.equal(s.scope, "tenant", `${s.key} is everyday and the person's`);
});

test("a tier is the registry's, and a setting the person cannot change is never everyday", () => {
  assert.equal(tierOf({ tier: "everyday", changeable: true }), "everyday");
  assert.equal(tierOf({ tier: "advanced", changeable: true }), "advanced");
  assert.equal(tierOf({ changeable: true }), "advanced", "no tier reads as advanced");
  assert.equal(tierOf({ tier: "everyday", changeable: false }), "advanced");
});

test("the photo-size settings (P9-06) are in Models and thinking: the edges everyday, the quality advanced", () => {
  const v = sectionView(reg, "thinking");
  assert.deepEqual(
    v.everyday.map((s) => s.key).filter((k) => k.startsWith("uploads.")),
    ["uploads.image_max_edge_hosted", "uploads.image_max_edge_local"],
  );
  assert.ok(v.advanced.some((g) => g.heading === "Photo size" && g.settings.some((s) => s.key === "uploads.image_quality")));
  const hits = searchSettings(reg, "photo");
  const mine = hits.filter((h) => h.setting.key.startsWith("uploads.image_"));
  assert.ok(mine.length >= 3);
  for (const h of mine.filter((h) => h.setting.key.includes("max_edge") || h.setting.key.includes("quality"))) {
    assert.equal(h.section, "thinking");
    assert.equal(h.crumb, "Models and thinking › Photo size");
  }
});

test("Advanced is folded with a line on what is inside", () => {
  const chats = sectionView(reg, "chats");
  assert.ok(chats.advancedCount > 10);
  assert.ok(chats.preview.length > 0);
  assert.ok(chats.preview.includes("Long chats"), chats.preview);
  for (const id of ids) {
    const v = sectionView(reg, id);
    if (v.advancedCount > 0) assert.ok(v.preview !== "", `${id}'s Advanced says what is inside`);
  }
  // Several headings inside: the headings. One: the first settings' names.
  const two = [entry({ key: "chats.compact" }), entry({ key: "visuals.draw" })];
  assert.equal(previewOf(two), "Long chats, Charts and diagrams");
  const one = [entry({ key: "voice.max_listen", title: "Listening time" }), entry({ key: "voice.interim", title: "Show words as you speak" })];
  assert.equal(previewOf(one), "Show words as you speak, Listening time");
  const many = ["chats.compact", "visuals.draw", "voice.x", "styles.x", "uploads.x", "artifacts.x", "share.x", "interface.wait_x"].map((key) => entry({ key }));
  assert.match(previewOf(many), /, and 2 more$/);
  assert.equal(previewOf([]), "");
});

test("the search finds every setting by its name, its description, its section and its key, Advanced and install-wide included", () => {
  for (const s of reg) {
    if (drawnApart.includes(s.key)) continue;
    const by = (q: string) => searchSettings(reg, q).some((h) => h.setting.key === s.key);
    assert.ok(by(titleOf(s)), `${s.key} is found by its name`);
    assert.ok(by(s.key), `${s.key} is found by its key`);
    // A word of the description that is not in the name or the short line.
    const word = s.description
      .toLowerCase()
      .split(/[^a-z]+/)
      .find((w) => w.length > 6 && !`${titleOf(s)} ${s.summary ?? ""}`.toLowerCase().includes(w));
    if (word) assert.ok(by(word), `${s.key} is found by "${word}" from its description`);
  }
  const memory = searchSettings(reg, "memory and knowledge");
  assert.ok(memory.length > 5 && memory.every((h) => matchesAll(h.setting, wordsOf("memory and knowledge"))));
  assert.ok(searchSettings(reg, "server address").some((h) => h.setting.key === "server.address" && !h.setting.changeable), "the install's settings are searched");
  assert.ok(searchSettings(reg, "compact").some((h) => h.tier === "advanced"), "Advanced settings are searched");
  assert.deepEqual(searchSettings(reg, "   "), [], "nothing typed finds nothing: the sections show instead");
  assert.deepEqual(searchSettings(reg, "qqzzxx"), []);
  assert.ok(!searchSettings(reg, "theme").some((h) => h.setting.key === "appearance.theme"), "the theme is the Appearance tiles, not a result");
});

test("results come in the order of the sections, the person's own first, and each section counts its own", () => {
  const hits = searchSettings(reg, "model");
  assert.ok(hits.length > 10);
  const order = hits.map((h) => ids.indexOf(h.section));
  assert.deepEqual(order, [...order].sort((a, b) => a - b), "in the order of the sidebar");
  const counts = hitCounts(hits);
  assert.equal(
    Object.values(counts).reduce((a, b) => a + (b ?? 0), 0),
    hits.length,
  );
  for (const h of hits) {
    assert.equal(h.crumb, crumbOf(h.setting));
    assert.ok(h.crumb.startsWith(sectionById(h.section)!.name));
  }
  const system = hits.filter((h) => h.section === "system");
  const firstInstall = system.findIndex((h) => !h.setting.changeable);
  if (firstInstall >= 0) assert.ok(system.slice(firstInstall).every((h) => !h.setting.changeable), "within a section the person's own come first");
});

test("what a search found is lit, in any case, wherever it is", () => {
  assert.deepEqual(marked("Photo size for photos", ["photo"]), [
    { text: "Photo", mark: true },
    { text: " size for ", mark: false },
    { text: "photo", mark: true },
    { text: "s", mark: false },
  ]);
  // Words that touch or overlap are lit as one.
  assert.deepEqual(marked("thinking", ["think", "king"]), [{ text: "thinking", mark: true }]);
  assert.deepEqual(marked("Plain", []), [{ text: "Plain", mark: false }]);
  assert.deepEqual(marked("", ["a"]), []);
  assert.equal(
    marked("Default model", ["mod"])
      .map((p) => p.text)
      .join(""),
    "Default model",
    "no letter is lost",
  );
});

test("a result found only by its description shows the words around what was found", () => {
  const s = entry({
    title: "Context fill",
    summary: "How full a call may be.",
    description: "The share of the model's context window a call may use before Keystone starts leaving out the oldest turns, which keeps room for the reply and the summary of what came before.",
  });
  assert.equal(hitLine(s, ["context"]), "How full a call may be.", "a word in the name keeps the short line");
  const line = hitLine(s, ["oldest"]);
  assert.ok(line.includes("oldest"));
  assert.ok(line.startsWith("…") || line.startsWith("The"));
  assert.ok(line.length < s.description.length + 2);
  assert.equal(hitLine(s, []), "How full a call may be.");
});

test("What you changed is exactly the person's own settings that differ from their defaults", () => {
  const mineChanged = { ...reg.find((s) => s.key === "voice.language")!, value: "fr-FR", overridden: true };
  const sameAsDefault = { ...reg.find((s) => s.key === "visuals.draw")!, overridden: true };
  const installChanged = { ...reg.find((s) => !s.changeable)!, value: "something else", overridden: true };
  const scheduled = { ...reg.find((s) => s.key === "agents.time_zone")!, value: "Example/Zone", overridden: true };
  const list = reg.map((s) => [mineChanged, sameAsDefault, installChanged, scheduled].find((x) => x.key === s.key) ?? s);
  const changed = changedSettings(list);
  assert.deepEqual(
    changed.map((s) => s.key),
    ["voice.language", "agents.time_zone"],
    "in the order of the sections; a value equal to the default and the install's settings are not listed",
  );
  assert.ok(changed.every((s) => s.changeable && isChanged(s)));
  assert.deepEqual(changedCounts(list), { chats: 1, schedules: 1 });
  assert.deepEqual(changeOf(mineChanged), { was: "Empty", now: "fr-FR" });
  assert.deepEqual(changeOf({ type: "bool", options: [], default: "false", value: "true" }), { was: "Off", now: "On" });
  // A section's Changed switch keeps the same ones.
  const chats = sectionView(list, "chats", true);
  assert.deepEqual([...chats.everyday, ...chats.advanced.flatMap((g) => g.settings)].map((s) => s.key), ["voice.language"]);
  assert.equal(sectionView(list, "chats").changed, 1);
  assert.equal(sectionView(list, "system", true).installCount, 0, "Changed hides the install's settings");
  assert.deepEqual(changedSettings(reg), [], "a person who changed nothing has nothing listed");
});

test("an old /settings/general address goes to the section that holds what it named", () => {
  assert.equal(generalTarget(""), "/settings");
  assert.equal(generalTarget("#"), "/settings");
  assert.equal(generalTarget("#agents.time_zone"), "/settings/schedules");
  assert.equal(generalTarget("#voice.language"), "/settings/chats");
  assert.equal(generalTarget("#scheduled-tasks"), "/settings/schedules");
  assert.equal(generalTarget("#Scheduled%20tasks"), "/settings/schedules");
  assert.equal(generalTarget("#location"), "/settings/profile");
  assert.equal(generalTarget("#what-a-model-is-sent"), "/settings/chats");
  assert.equal(generalTarget("#set-for-the-whole-install"), "/settings");
  assert.equal(generalTarget("#models-and-thinking"), "/settings/thinking");
  assert.equal(generalTarget("#system"), "/settings/system");
  assert.equal(generalTarget("#%E0%A4%A"), "/settings", "a broken anchor goes to the home");
  assert.equal(generalTarget("#nothing-like-it"), "/settings");
});

test("every heading of the registry has a section, and a person's own heading is rarely left to System and limits", () => {
  const mine = reg.filter((s) => s.changeable && !drawnApart.includes(s.key));
  const leftOver = [...new Set(mine.filter((s) => sectionOf(s.key) === "system").map((s) => headingOf(s.key)))];
  // Whatever lands in System and limits is a limit of a screen or an install's own: never a heading the owner named.
  for (const h of leftOver) assert.ok(!["Chats", "Models", "Memory", "Tools", "Location", "Weather", "Photo size"].includes(h), `${h} fell to System and limits`);
});
