// The phone pass (P10-05): the values behind the faults it fixed. Node draws
// no page, so there is no measured size here; what is held is what each
// stylesheet says, read from its source as other tests here do. Every rule
// below was a fault seen in a browser at 390 pixels wide and looked at again
// after the fix.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

function sheet(name: string): string {
  return readFileSync(fileURLToPath(new URL(`../src/${name}`, import.meta.url)), "utf8");
}

/** The least a finger needs, in pixels. */
const finger = 44;

/**
 * Every rule of a stylesheet as its selectors and its body, with the media
 * query it sits in ("" outside one). A stylesheet here is plain CSS with
 * media queries one deep, which is all this reads.
 */
function rules(css: string): { media: string; selectors: string[]; body: string }[] {
  const out: { media: string; selectors: string[]; body: string }[] = [];
  const plain = css.replace(/\/\*[\s\S]*?\*\//g, "");
  let media = "";
  let depth = 0;
  let at = 0;
  while (at < plain.length) {
    const open = plain.indexOf("{", at);
    const close = plain.indexOf("}", at);
    if (close === -1) break;
    if (open !== -1 && open < close) {
      const head = plain.slice(at, open).trim();
      if (head.startsWith("@media")) {
        media = head;
        depth = 1;
        at = open + 1;
        continue;
      }
      if (head.startsWith("@")) {
        // @keyframes and the like: skip the whole block.
        let level = 1;
        let i = open + 1;
        while (i < plain.length && level > 0) {
          if (plain[i] === "{") level++;
          if (plain[i] === "}") level--;
          i++;
        }
        at = i;
        continue;
      }
      const end = plain.indexOf("}", open);
      out.push({ media, selectors: head.split(",").map((s) => s.trim()), body: plain.slice(open + 1, end) });
      at = end + 1;
      continue;
    }
    // A closing brace with no rule before it ends the media query.
    if (depth === 1) {
      media = "";
      depth = 0;
    }
    at = close + 1;
  }
  return out;
}

/** A declaration's value in pixels, from the last rule for the selector that a phone's width reads. */
function onPhone(css: string, selector: string, property: string): number | undefined {
  let found: number | undefined;
  for (const rule of rules(css)) {
    if (!rule.selectors.includes(selector)) continue;
    const wide = /min-width/.test(rule.media);
    if (wide) continue;
    const match = new RegExp(`(?:^|[;\\s])${property}:\\s*(-?\\d+)px`).exec(rule.body);
    if (match) found = Number(match[1]);
  }
  return found;
}

test("the reader reads a stylesheet's rules with their media queries", () => {
  const read = rules(".a,\n.b {\n  min-height: 40px;\n}\n\n@media (max-width: 760px) {\n  .a {\n    min-height: 44px;\n  }\n}\n\n.c {\n  width: 1px;\n}\n");
  assert.deepEqual(
    read.map((r) => [r.media, r.selectors.join(" "), r.body.trim()]),
    [
      ["", ".a .b", "min-height: 40px;"],
      ["@media (max-width: 760px)", ".a", "min-height: 44px;"],
      ["", ".c", "width: 1px;"],
    ],
  );
  assert.equal(onPhone(".a { min-height: 40px; }\n@media (max-width: 760px) { .a { min-height: 44px; } }", ".a", "min-height"), 44);
  assert.equal(onPhone(".a { min-height: 40px; }\n@media (min-width: 900px) { .a { min-height: 48px; } }", ".a", "min-height"), 40);
});

test("the chat's list holds its own off-screen words, so the page around it has nothing to scroll", () => {
  // .offscreen is placed out of the flow. Before P10-05 the nearest placed
  // box was .chat, outside the list, so the words did not scroll with the
  // list and made .content as tall as the whole conversation: a swipe moved
  // the page, composer and all. Seen as .content 3,001 pixels tall in a
  // window of 844; with this rule it is 844.
  const chat = sheet("chat.css");
  const list = rules(chat).find((r) => r.media === "" && r.selectors.includes(".chat-scroll"));
  assert.ok(list, ".chat-scroll has a rule");
  assert.match(list.body, /position:\s*relative;/, "the list is the place its off-screen words are put against");
  assert.match(list.body, /overflow-y:\s*auto;/, "and it is still the thing that scrolls");
  const off = rules(chat).find((r) => r.media === "" && r.selectors.includes(".offscreen"));
  assert.ok(off, ".offscreen has a rule");
  assert.match(off.body, /position:\s*absolute;/, "the words are still out of the flow, which is why the list must hold them");
});

test("on a phone a button, a box, a dropdown and an icon's button are a finger tall", () => {
  const frame = sheet("styles.css");
  assert.equal(onPhone(frame, ".button", "min-height"), finger);
  assert.equal(onPhone(frame, ".input", "min-height"), finger);
  assert.equal(onPhone(frame, ".icon-button", "min-height"), finger);
  assert.equal(onPhone(frame, ".icon-button", "min-width"), finger);
});

test("in a chat on a phone, what is pressed is a finger tall", () => {
  const chat = sheet("chat.css");
  assert.equal(onPhone(chat, ".copy-button", "min-height"), finger, "copy, and a drawing's buttons");
  assert.equal(onPhone(chat, ".copy-button", "min-width"), finger);
  assert.equal(onPhone(chat, ".step-button", "min-height"), finger, "a step that opens");
  assert.equal(onPhone(sheet("visuals.css"), ".visual-head", "min-height"), finger, "the bar that holds a drawing's buttons");
  const panel = sheet("artifacts.css");
  assert.equal(onPhone(panel, ".artifact-tab", "min-height"), finger, "Preview, Source, Compare");
  assert.equal(onPhone(panel, ".artifact-version select", "min-height"), finger, "an artifact's version");
});

/**
 * A text link keeps its line and is pressed over more of it: padding above
 * and below, taken back by the same margin. What is pressed is the line
 * plus both paddings.
 */
function pressed(css: string, selector: string, line: number): number {
  const rule = rules(css).find((r) => /max-width/.test(r.media) && r.selectors.includes(selector));
  assert.ok(rule, `${selector} has a rule for a phone`);
  const padding = /padding:\s*(\d+)px/.exec(rule.body);
  assert.ok(padding, `${selector} has padding on a phone`);
  const margin = /margin(?:-top)?:\s*-(\d+)px/.exec(rule.body);
  assert.ok(margin, `${selector} takes the padding back with a margin`);
  assert.equal(margin[1], padding[1], `${selector}: the margin takes back what the padding adds`);
  return line + 2 * Number(padding[1]);
}

test("a text link in a card is pressed over a finger's height and its line does not move", () => {
  // The lines are what the browser measured at 390 pixels: 17 for a 13 pixel
  // button, 24 for the links with a line height of their own.
  assert.ok(pressed(sheet("approval.css"), ".approval-toggle", 17) >= finger, "Show what it will be sent");
  assert.ok(pressed(sheet("subagents.css"), ".lane-toggle", 17) >= finger, "Show its steps");
  assert.ok(pressed(sheet("subagents.css"), ".lane-link", 17) >= finger, "Open its chat, under a lane");
  assert.ok(pressed(sheet("tasks.css"), ".task-note-link", 24) >= finger, "Open its chat, on a task's note");
});

test("on the other screens on a phone, what is pressed is a finger tall", () => {
  const tall: [string, string, string][] = [
    ["chat.css", ".menu-item", "a row of a menu"],
    ["chat-tools.css", ".outline-box", "the outline's search box"],
    ["styles.css", ".theme-option", "Light, Dark and System"],
    ["styles.css", ".sidebar-head .brand", "the wordmark, the way home"],
    ["side-menu.css", ".side-heading-button", "the heading that folds Pinned"],
    ["projects.css", ".project-title", "a project's name"],
    ["projects.css", ".project-small", "Edit, Add files, Change"],
    ["manage-chats.css", ".manage-check.manage-check-all", "Select all shown"],
    ["manage-chats.css", ".manage-chip", "a filter in Recents"],
    ["settings.css", ".set-small", "a small button in Settings"],
    ["settings.css", ".set-details", "Details"],
    ["settings.css", ".set-check", "a tick box's row"],
    ["settings-sections.css", ".sg-chip", "a chip"],
    ["share.css", ".share-address", "a share link's address"],
    ["admin-people.css", ".adm-tab", "the admin's tabs"],
    ["admin-settings.css", ".as-back", "the way back to all people"],
    ["artifacts.css", ".artifact-page-brand", "the wordmark on an artifact's own page"],
    ["wiki-jobs.css", ".wiki-job-more", "a wiki job's Details"],
  ];
  for (const [file, selector, what] of tall) assert.equal(onPhone(sheet(file), selector, "min-height"), finger, what);
  assert.equal(onPhone(sheet("manage-chats.css"), ".manage-search", "height"), finger, "the Recents search box");
  assert.equal(onPhone(sheet("manage-chats.css"), ".manage-select", "height"), finger, "the order of Recents");
});

test("a text link on the other screens is pressed over a finger's height and its line does not move", () => {
  // The lines are what the browser measured at 390 pixels.
  assert.ok(pressed(sheet("memory.css"), ".mem-link", 17) >= finger, "Mark sensitive");
  assert.ok(pressed(sheet("projects.css"), ".project-crumb", 24) >= finger, "back to Projects");
  assert.ok(pressed(sheet("scheduled.css"), ".sched-open", 20) >= finger, "a run's Open");
  assert.ok(pressed(sheet("settings.css"), ".set-switch", 24) >= finger, "a switch");
  assert.ok(pressed(sheet("share.css"), ".share-chat-title", 24) >= finger, "a link's chat");
  assert.ok(pressed(sheet("wiki-jobs.css"), ".wiki-fold-button", 24) >= finger, "a fold's heading");
});

test("no tag, label or table heading is under 12 pixels on a phone", () => {
  const words: [string, string][] = [
    ["styles.css", ".nav-heading"],
    ["operations.css", ".ops-over"],
    ["operations.css", ".ops-tag"],
    ["operations.css", ".ops-table thead th"],
    ["model-picker.css", ".model-tag"],
    ["settings.css", ".set-where"],
  ];
  for (const [file, selector] of words) assert.equal(onPhone(sheet(file), selector, "font-size"), 12, selector);
});

test("a long address and a pair of boxes stay inside a phone's screen", () => {
  const settings = rules(sheet("settings.css")).find((r) => /max-width/.test(r.media) && r.selectors.includes(".set-hint .set-mono"));
  assert.match(settings?.body ?? "", /overflow-wrap:\s*anywhere;/, "the address on Admin access breaks");
  const boxes = rules(sheet("admin-connectors.css")).find((r) => /max-width/.test(r.media) && r.selectors.includes(".ac-fields"));
  assert.match(boxes?.body ?? "", /minmax\(0, 1fr\) minmax\(0, 1fr\)/, "two boxes share the row and neither pushes it wider");
});
