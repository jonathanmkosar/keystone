// The Memory screen's rules (P6-09): the order and names of its groups, the
// words for when a page changed, what an import is said to have done, and
// the wiring of its screens, read from the source as other tests here do.
// Every name here is invented.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { alsoWords, byTitle, exportWords, factsOf, groupChoices, groupFrom, groupName, groupShown, hasPages, importWords, inOrder, memorySwitches, revisedWords, updatedWords } from "../src/memoryPages.ts";

function source(path: string): string {
  return readFileSync(fileURLToPath(new URL(path, import.meta.url)), "utf8");
}

test("the groups come as You, Topics, Areas, People, then the rest by name", () => {
  const spaces = ["memory", "people", "Boat Shed", "topics", "areas", "allotment", "you"].map((name) => ({ name }));
  assert.deepEqual(
    inOrder(spaces).map((s) => groupName(s.name)),
    ["You", "Topics", "Areas", "People", "allotment", "Boat Shed", "memory"],
  );
  assert.equal(spaces[0].name, "memory", "the list given is left as it was");
});

test("a group's pages come by title, numbers in order", () => {
  const titles = ["Wine", "coffee", "Week 10", "Week 9", "Cooking"].map((title) => ({ title }));
  assert.deepEqual(
    byTitle(titles).map((p) => p.title),
    ["coffee", "Cooking", "Week 9", "Week 10", "Wine"],
  );
});

test("when a page changed is said as a person would", () => {
  const now = new Date("2026-03-20T12:00:00Z");
  const ago = (ms: number) => new Date(now.getTime() - ms).toISOString();
  const minute = 60_000;
  const hour = 60 * minute;
  const day = 24 * hour;
  for (const [when, want] of [
    [ago(20_000), "Updated just now"],
    [ago(minute), "Updated a minute ago"],
    [ago(59 * minute), "Updated 59 minutes ago"],
    [ago(hour), "Updated an hour ago"],
    [ago(4 * hour), "Updated 4 hours ago"],
    [ago(30 * hour), "Updated yesterday"],
    [ago(3 * day), "Updated 3 days ago"],
    [ago(8 * day), "Updated last week"],
    [ago(21 * day), "Updated 3 weeks ago"],
    [ago(40 * day), "Updated last month"],
    [ago(125 * day), "Updated 4 months ago"],
    [ago(400 * day), "Updated last year"],
    [ago(800 * day), "Updated 2 years ago"],
    [ago(-5 * minute), "Updated just now"],
  ] as const) {
    assert.equal(updatedWords(when, now), want, when);
  }
  assert.equal(updatedWords(undefined, now), "");
  assert.equal(updatedWords("", now), "");
  assert.equal(updatedWords("not a date", now), "");
});

test("the facts kept from chats are counted, with the newest", () => {
  const space = {
    name: "memory",
    sensitive: false,
    pages: [],
    more_pages: 0,
    memories: [
      { facts: ["Keeps two hives.", "Bakes rye on Saturdays."], added: "2026-03-02T09:00:00Z" },
      { facts: ["Lives by the harbour."], added: "2026-03-09T09:00:00Z" },
    ],
  };
  assert.deepEqual(factsOf(space), { count: 3, newest: "2026-03-09T09:00:00Z" });
  assert.deepEqual(factsOf({ ...space, memories: [] }), { count: 0, newest: "" });
});

test("an import says what it did", () => {
  const none = { added: 0, changed: 0, same: 0, spaces: [], skipped: [] };
  assert.equal(importWords({ ...none, added: 66 }), "Brought in 66 pages: 66 new.");
  assert.equal(importWords({ ...none, added: 1 }), "Brought in 1 page: 1 new.");
  assert.equal(
    importWords({ ...none, added: 2, changed: 1, same: 5, skipped: [{ file: "notes.txt", why: "not a Markdown file" }] }),
    "Brought in 8 pages: 2 new, 1 changed, 5 already here as they are. 1 thing was skipped.",
  );
  assert.equal(importWords({ ...none, same: 1 }), "Brought in 1 page: 1 already here as it is.");
  assert.equal(importWords({ ...none, skipped: [{ file: "a", why: "x" }, { file: "b", why: "y" }] }), "Nothing was brought in. 2 things were skipped.");
  // A copy of a whole memory brings more than pages (P28-01).
  assert.equal(importWords({ ...none, added: 1, kept: 2, sources: 3, facts: 5, profile: true }), "Brought in 3 pages: 1 new, 2 newer here, and kept. Also 3 memories and your profile.");
  assert.equal(importWords({ ...none, sources: 1 }), "Brought in 1 memory.");
});

test("a new page's group is one of the four, a space there is, or a name of the person's own", () => {
  assert.deepEqual(groupChoices([{ name: "people" }, { name: "memory" }, { name: "Boat Shed" }, { name: "memory" }]), ["you", "topics", "areas", "people", "Boat Shed", "memory"]);
  assert.equal(groupFrom("  Boat   Shed "), "Boat Shed");
  assert.equal(groupFrom("home/garden"), "home garden");
  assert.equal(groupFrom("People"), "people");
  assert.equal(groupFrom("topics"), "topics");
  assert.equal(groupFrom(" / "), "");
});

test("the screens are routed, and every way to change a page asks first or can be cancelled", () => {
  const app = source("../src/App.tsx");
  for (const path of ["/memory", "/memory/new", "/memory/pages/:id", "/memory/from-chats/:space"]) {
    assert.ok(app.includes(`<Route path="${path}"`), `App routes ${path}`);
  }
  const memory = source("../src/Memory.tsx");
  // New page is offered only to a store that takes pages, and Import to one
  // that takes pages or sources (P28-01).
  assert.match(memory, /\{m\.store\.can_write_pages && \(\s*<Link className="button button-primary" to="\/memory\/new">/);
  assert.match(memory, /\{\(m\.store\.can_write_pages \|\| m\.store\.can_add\) && \(\s*<button type="button" className="button" disabled=\{busy\} onClick=\{\(\) => pick/);
  // What forgetting does in this store is behind the i, not a paragraph.
  assert.equal(memory.match(/points=\{\[[^\]]*store\.note\]\}/g)?.length, 2);
  assert.doesNotMatch(memory, /mem-store">\{loaded\.memory\.store\.note\}/);
  // Removing a page is asked about before it is done.
  assert.match(memory, /Remove this page\? It is taken out of your knowledge store for good\./);
  assert.match(memory, /onClick=\{\(\) => void remove\(\)\}/);
  // A sensitive group's rows wait to be shown.
  // A sensitive group starts hidden: nothing is revealed until asked, and
  // the rows are worked out from the label (groupShown, tested below).
  assert.match(memory, /const \[revealed, setRevealed\] = useState\(false\)/);
  assert.match(memory, /groupShown\(sp\.sensitive, revealed\)/);
  // Telling Keystone what to change is offered on a page that can be
  // changed, while it is being read, and posts the words to the page's own route.
  assert.match(memory, /mode === "read" && page\.can_change && \(\s*<form className="mem-tell"/);
  assert.match(memory, /placeholder="Tell Keystone what to change"/);
  assert.match(source("../src/memoryCalls.ts"), /call\("POST", `\$\{pagePath\(id\)\}\/revise`, \{ ask \}\)/);
  // A group is marked sensitive at once, and normal again only after asking.
  assert.match(memory, /onClick=\{\(\) => \(sp\.sensitive \? setAsking\(\(a\) => !a\) : void mark\(true\)\)\}/);
  assert.match(memory, /Its pages may then be given to any model you use, hosted ones included\./);
  assert.match(source("../src/memoryCalls.ts"), /call\("PUT", `\$\{memoryPath\}\/spaces\/\$\{encodeURIComponent\(name\)\}`, \{ sensitive \}\)/);
  // The import sends the file as it is, to the import route.
  const calls = source("../src/memoryCalls.ts");
  assert.match(calls, /fetch\(`\$\{memoryPath\}\/import`, \{\s*method: "POST",\s*credentials: "same-origin",\s*headers: \{ Accept: "application\/json", "Content-Type": "application\/zip" \},\s*body: file,/);
});

test("the switches are the three memory settings, in the screen's order, each one that works", () => {
  const one = (key: string, over: Record<string, unknown> = {}) => ({ key, title: `Title of ${key}`, summary: `What ${key} does.`, type: "bool", value: "true", changeable: true, ...over });
  const all = [one("chats.recap", { value: "false" }), one("knowledge.adapter", { type: "string", value: "built-in" }), one("knowledge.memory"), one("knowledge.recall")];
  assert.deepEqual(memorySwitches(all), [
    { key: "knowledge.recall", title: "Title of knowledge.recall", summary: "What knowledge.recall does.", on: true },
    { key: "knowledge.memory", title: "Title of knowledge.memory", summary: "What knowledge.memory does.", on: true },
    { key: "chats.recap", title: "Title of chats.recap", summary: "What chats.recap does.", on: false },
  ]);
  // One the person may not change, one that is no switch, and one the registry lost are left out.
  const some = [one("knowledge.recall", { changeable: false }), one("knowledge.memory", { type: "string" }), one("chats.recap", { title: "", summary: undefined })];
  assert.deepEqual(memorySwitches(some), [{ key: "chats.recap", title: "chats.recap", summary: "", on: true }]);
  assert.deepEqual(memorySwitches([]), []);
});

test("the switches the Memory screen shows are settings the registry has, on-or-off and the person's own", () => {
  const registry = [
    ...(JSON.parse(source("../../../settings/knowledge.json")) as { settings: { key: string; type: string; scope: string }[] }).settings,
    ...(JSON.parse(source("../../../settings/chats.json")) as { settings: { key: string; type: string; scope: string }[] }).settings,
  ];
  for (const key of ["knowledge.recall", "knowledge.memory", "chats.recap"]) {
    const s = registry.find((one) => one.key === key);
    assert.ok(s, `${key} is in the registry`);
    assert.equal(s.type, "bool", `${key} is on or off`);
    assert.equal(s.scope, "tenant", `${key} is the person's own`);
  }
  const memory = source("../src/Memory.tsx");
  // A switch keeps the setting through the settings route, and says so when it could not.
  assert.match(memory, /await setSetting\(row\.key, row\.on \? "false" : "true"\)/);
  assert.match(memory, /could not be changed\. It is as it was\./);
  assert.match(memory, /role="switch"\s+aria-checked=\{row\.on\}/);
  assert.match(memory, /<Row to="\/settings\/memory" title="More memory settings"/);
});

test("what a rewrite altered is said, and a page kept as it was offers nothing to put back", () => {
  const was = { title: "School run", summary: "Who takes the children.", body: "- Sam does Mondays." };
  assert.equal(revisedWords(was, { ...was }), "");
  assert.equal(revisedWords(was, { ...was, body: "- Sam does Mondays.\n- Dana does Fridays." }), "Keystone changed the words.");
  assert.equal(revisedWords(was, { ...was, title: "The school run", body: "x" }), "Keystone changed the title and the words.");
  assert.equal(revisedWords(was, { title: "a", summary: "b", body: "c" }), "Keystone changed the title, the opening line and the words.");
  const memory = source("../src/Memory.tsx");
  // The page as it was is held before the call, and put back through the page's own route.
  assert.match(memory, /const was = \{ title: page\.title, summary: page\.summary, body: page\.body \};\s+const now = await reviseMemoryPage\(page\.id, words\);/);
  assert.match(memory, /await changeMemoryPage\(page\.id, before\.draft\)/);
  assert.match(memory, /The page could not be put back\. It is as Keystone wrote it\./);
  // A change by hand ends the offer.
  assert.match(memory, /await changeMemoryPage\(page\.id, d\) \}\);\s+setBefore\(null\);/);
});

test("an export is offered when there is a page, as a file to save, and says it is not encrypted", () => {
  assert.equal(hasPages([]), false);
  assert.equal(hasPages([{ pages: [], more_pages: 0 }]), false);
  assert.equal(hasPages([{ pages: [], more_pages: 0 }, { pages: [{}], more_pages: 0 }]), true);
  assert.equal(hasPages([{ pages: [], more_pages: 3 }]), true);
  assert.match(exportWords, /sensitive groups too and is not encrypted/);
  assert.match(source("../src/Memory.tsx"), /<SaveCopy pages=\{hasPages\(m\.spaces\)\}/);
  assert.match(source("../src/MemoryCopy.tsx"), /\{pages && \(\s*<a\s+className="mem-link"\s+href=\{memoryExportURL\}\s+download/);
  assert.match(source("../src/memoryCalls.ts"), /export const memoryExportURL = `\$\{memoryPath\}\/export`;/);
});

test("every class the Memory screens use is styled, and no colour is written outside the tokens", () => {
  const css = source("../src/memory.css");
  const used = new Set<string>();
  for (const m of source("../src/Memory.tsx").matchAll(/className=(?:"([^"]+)"|\{[^}]*?"([^"]+)"[^}]*?"([^"]+)"[^}]*\})/g)) {
    for (const part of m.slice(1)) for (const c of (part ?? "").split(/\s+/)) if (c.startsWith("mem-")) used.add(c);
  }
  assert.ok(used.size > 30, `found ${used.size} classes`);
  for (const c of used) assert.ok(css.includes(`.${c}`), `memory.css styles .${c}`);
  assert.doesNotMatch(css, /#[0-9a-fA-F]{3,8}\b|rgb\(|hsl\(/, "colours come from the tokens");
});

test("a group's rows follow its label, and a label change forgets that the rows were asked for", () => {
  assert.equal(groupShown(false, false), true, "a normal group shows its rows");
  assert.equal(groupShown(false, true), true);
  assert.equal(groupShown(true, false), false, "a sensitive group hides them until asked");
  assert.equal(groupShown(true, true), true);
  const screen = source("../src/Memory.tsx");
  assert.match(screen, /const shown = groupShown\(sp\.sensitive, revealed\)/, "the rows are worked out from the label each time");
  assert.match(screen, /await labelMemorySpace\(sp\.name, sensitive\);\s+setRevealed\(false\);/, "marking a group forgets the asking");
  assert.doesNotMatch(screen, /useState\(!sp\.sensitive\)/, "the rows are not held from the first label");
});

test("the screen says which other stores chats read", () => {
  assert.equal(alsoWords(undefined), "");
  assert.equal(alsoWords([{ adapter: "built-in", pages: 12 }]), "Chats also read Keystone's built-in store: 12 pages.");
  assert.equal(alsoWords([{ adapter: "waymarks", pages: 0 }]), "Chats also read Waymarks.");
  assert.equal(alsoWords([{ adapter: "waymarks", pages: 0, unavailable: true }]), "Chats also read Waymarks, which does not answer just now.");
});
