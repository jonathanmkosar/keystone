// The frame of Settings (P10-16, P10-18): every route held to a section or
// a page and every section to a route, the old addresses still working, the
// sidebar with its search and What you changed, the three theme tiles, the
// layout on a computer and a phone, and Sign out calling App's own
// sign-out. The screens are React, which Node does not draw, so the parts
// that are wiring are read from the source, as other tests here do.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { appearanceNote, builtScreens, computerWidth, oldAddresses, pageScreens, screenOf, sectionScreens, signOutLabel, themeTiles, tilesFor, type Theme } from "../src/settingsHome.ts";
import { sections } from "../src/settingsView.ts";

function source(path: string): string {
  return readFileSync(fileURLToPath(new URL(path, import.meta.url)), "utf8");
}

const settingsTsx = source("../src/Settings.tsx");
const sectionsTsx = source("../src/SettingsSections.tsx");
const appTsx = source("../src/App.tsx");
const iconTsx = source("../src/Icon.tsx");
const homeCss = source("../src/settings-home.css");
const sectionsCss = source("../src/settings-sections.css");
const viteConfig = source("../vite.config.ts");
const tokens = JSON.parse(source("../../../design/tokens-draft.json")) as { themes: Record<string, Record<string, string>> };

/** The routes under /settings: each path, and whether it only sends elsewhere. */
function routes(): { path: string; to?: string }[] {
  const out: { path: string; to?: string }[] = [];
  for (const m of settingsTsx.matchAll(/<Route path="([^"]+)" element=\{(<[^\n]*?)\} \/>/g)) {
    const to = /<Navigate to=\{?"?([^"}]+)"?\}?/.exec(m[2]!)?.[1];
    out.push({ path: m[1]!, to });
  }
  return out;
}

/** The part of a stylesheet inside its container query for room. */
function roomy(css: string): string {
  const i = css.indexOf("@container (min-width: ");
  return i < 0 ? "" : css.slice(i);
}

test("every section, What you changed and every page is a route, and nothing else is a screen", () => {
  const screens = routes()
    .filter((r) => r.to === undefined)
    .map((r) => r.path)
    .filter((p) => !p.includes("/") && p !== "*");
  assert.deepEqual([...screens].sort(), [...builtScreens].sort());
  assert.deepEqual([...sectionScreens], sections.map((s) => s.id));
  for (const id of sectionScreens) assert.match(settingsTsx, new RegExp(`<Route path="${id}" element=\\{<SectionPage id="${id}" `), `${id} is drawn as a section`);
  for (const p of pageScreens) assert.ok(screens.includes(p), `${p} keeps its own screen`);
  assert.match(settingsTsx, /<Route path="changed" element=\{<ChangedPage /);
  assert.match(settingsTsx, /<Route index element=\{<Pick \/>\} \/>/, "/settings itself is the sidebar, not a jump to a section");
});

test("every address that worked before still does: General goes to the section its anchor names", () => {
  const paths = routes().map((r) => r.path);
  for (const p of ["profile", "appearance", "models", "general", "connectors", "connectors/google", "web-search", "styles", "approvals", "usage", "sharing", "admin-access", "spend", "operations"]) {
    assert.ok(paths.includes(p), `/settings/${p} has a route`);
  }
  const to = Object.fromEntries(routes().map((r) => [r.path, r.to]));
  for (const [path, target] of Object.entries(oldAddresses)) assert.equal(to[path], target);
  assert.equal(to["*"], "/settings");
  assert.match(settingsTsx, /<Route path="general" element=\{<Navigate to=\{generalTarget\(hash\)\} replace \/>\} \/>/);
  assert.doesNotMatch(settingsTsx, /GeneralSettings/, "General, the one long page, is gone");
});

test("screenOf names the screen a path is on", () => {
  assert.equal(screenOf("/settings"), "");
  assert.equal(screenOf("/settings/"), "");
  assert.equal(screenOf("/settings/thinking"), "thinking");
  assert.equal(screenOf("/settings/connectors/google"), "connectors");
  assert.equal(screenOf("/chats/1"), "");
});

test("the sidebar: the search, What you changed, the four groups of sections, and Sign out last", () => {
  const bar = settingsTsx.slice(settingsTsx.indexOf("function Sidebar("), settingsTsx.indexOf("// The sections"));
  assert.match(bar, /type="search"[\s\S]*aria-label="Search all settings"/);
  assert.match(bar, /to="\/settings\/changed"/);
  assert.match(bar, /sectionGroups\.map/);
  assert.match(bar, /hitCounts\(searchSettings\(/, "while a search is typed each section counts what it found");
  assert.match(bar, /is-faded/, "and a section that found none fades");
  assert.match(bar, /changedCounts\(/);
  assert.ok(bar.lastIndexOf("set-signout") > bar.lastIndexOf("sectionsIn("), "Sign out comes after every section");
  assert.match(bar, /className="set-list-row set-signout" onClick=\{onSignOut\}/);
  assert.equal(signOutLabel, "Sign out");
  assert.match(homeCss, /\.set-signout \{\s*color: var\(--err\);/);
  assert.match(appTsx, /<Settings [^\n]*onSignOut=\{leave\}/);
  assert.match(appTsx, /const leave = useCallback\(async \(\) => \{\s*try \{\s*await signOut\(\);/);
});

test("on a computer, / goes to the search unless the person is typing; nothing takes the focus by itself", () => {
  assert.equal(computerWidth, 761, "a phone is 760px and under");
  assert.match(settingsTsx, /e\.key !== "\/"/);
  assert.match(settingsTsx, /INPUT\|TEXTAREA\|SELECT/);
  assert.match(settingsTsx, /matchMedia\(`\(min-width: \$\{computerWidth\}px\)`\)/);
  assert.doesNotMatch(settingsTsx + sectionsTsx, /autoFocus/);
  // The only focus is the one the key asks for.
  assert.equal(settingsTsx.match(/\.focus\(/g)?.length ?? 0, 1);
});

test("a search shows its results in place of the open screen, and opening a screen ends it", () => {
  assert.match(settingsTsx, /<SearchResults data=\{data\}/);
  assert.match(settingsTsx, /useEffect\(\(\) => \{\s*setQuery\(""\);/);
  assert.match(homeCss, /\.set-split\.is-searching \.set-home > \.set-group,/);
});

test("every section's icon is drawn by Icon.tsx", () => {
  for (const s of [...sections, { icon: "signout", name: signOutLabel }]) {
    assert.match(iconTsx, new RegExp(`^\\s+${s.icon}:`, "m"), `${s.name} wears ${s.icon}`);
  }
});

test("a screen has a way back: to the list on a phone, and from a page of its own to its section", () => {
  assert.match(settingsTsx, /<Link to=\{back\.to\} className=\{back\.to === "\/settings" \? "set-back" : "set-back is-up"\}>\s*<Icon name="back"/);
  assert.match(iconTsx, /^\s+back:/m);
  assert.match(roomy(homeCss), /\.set-back:not\(\.is-up\),\s*\.set-search-jump \{\s*display: none;/, "with room the list is beside the section, so only a page has a back arrow");
});

test("the sidebar is never a sticky full-height column that breaks when the window is resized", () => {
  for (const css of [homeCss, sectionsCss]) {
    assert.doesNotMatch(css, /position:\s*sticky/);
    assert.doesNotMatch(css, /100vh|100dvh/);
  }
  assert.match(roomy(homeCss), /grid-template-columns: minmax\(220px, 260px\) minmax\(0, 1fr\);/, "with room, a fluid sidebar and the section beside it");
});

test("on a phone: 16px words, 44px targets, the list or one section", () => {
  assert.match(homeCss, /\.set-split\.at-home \.set-screen,\s*\.set-split\.has-screen \.set-home \{\s*display: none;/);
  assert.match(homeCss, /\.set-list-row \{[^}]*min-height: 52px;[^}]*font: 500 16px\/22px/);
  assert.match(homeCss, /\.set-search \.input \{[^}]*min-height: 44px;/);
  assert.match(homeCss, /\.set-search-jump \{[^}]*width: 44px;\s*height: 44px;/);
  const phone = sectionsCss.slice(sectionsCss.lastIndexOf("@media (max-width: 760px)"));
  for (const sel of [".sx-show-b", ".sx-reset", ".sg-act", ".sg-pick", ".sg-switch"]) assert.match(phone, new RegExp(`\\${sel} \\{[^}]*min-height: 44px;`), `${sel} is a thumb's size`);
  assert.match(sectionsCss, /\.settings \.input \{\s*font-size: 16px;/);
});

test("the three theme tiles are Light, Dark and System, and exactly the chosen one is lit", () => {
  assert.deepEqual(
    themeTiles.map((t) => [t.value, t.label]),
    [
      ["light", "Light"],
      ["dark", "Dark"],
      ["system", "System"],
    ],
  );
  for (const choice of ["light", "dark", "system"] as Theme[]) {
    assert.deepEqual(
      tilesFor(choice)
        .filter((t) => t.chosen)
        .map((t) => t.value),
      [choice],
    );
  }
  assert.match(appearanceNote, /follows your device/);
});

test("the tiles are Appearance's and wear and keep the theme as the theme switch did: App's chooseTheme", () => {
  assert.match(settingsTsx, /<Route path="appearance" element=\{<SectionPage id="appearance" shared=\{shared\} top=\{<Appearance \{\.\.\.props\} \/>\} \/>\} \/>/);
  assert.match(settingsTsx, /<ThemeTiles choice=\{theme\} onChoose=\{onTheme\} \/>/);
  assert.match(settingsTsx, /onClick=\{\(\) => onChoose\(t\.value\)\}/);
  assert.match(settingsTsx, /role="radio"\s+aria-checked=\{t\.chosen\}/);
  assert.match(appTsx, /<Settings [^\n]*theme=\{theme\} onTheme=\{chooseTheme\}/);
  assert.match(appTsx, /const chooseTheme = useCallback\(\s*\(choice: ThemeChoice\) => \{\s*setTheme\(choice\);\s*setSetting\(themeSetting, choice\)/);
});

test("a tile draws its theme from that theme's own tokens, the chosen one outlined in copper, and no colour is written by hand", () => {
  assert.match(viteConfig, /--\$\{t\}-\$\{name\}/, "the build writes --light-* and --dark-* beside the page's tokens");
  const used = [...homeCss.matchAll(/var\(--(light|dark)-([a-z0-9]+)\)/g)];
  assert.ok(used.length >= 8);
  for (const [, theme, name] of used) assert.ok(tokens.themes[theme!]?.[name!] !== undefined, `--${theme}-${name} is a token`);
  assert.match(homeCss, /\.set-tile\.is-on \.set-tile-art \{\s*box-shadow: 0 0 0 2px var\(--accent\);/);
  assert.match(homeCss, /\.set-tile\.is-on \.set-tile-label \{\s*color: var\(--accent\);/);
  for (const css of [homeCss, sectionsCss]) assert.doesNotMatch(css, /#[0-9a-fA-F]{3,8}\b/, "no colour written by hand");
  for (const [, name] of [...homeCss.matchAll(/var\(--([a-z0-9]+)\)/g), ...sectionsCss.matchAll(/var\(--([a-z0-9]+)\)/g)]) {
    if (name!.startsWith("font")) continue;
    assert.ok(tokens.themes.light![name!] !== undefined && tokens.themes.dark![name!] !== undefined, `--${name} is a token of both themes`);
  }
});

test("Advanced folds behind a button that says whether it is open, and starts folded each time a section opens", () => {
  assert.match(sectionsTsx, /aria-expanded=\{advancedOpen\}/);
  assert.match(sectionsTsx, /const \[advancedOpen, setAdvancedOpen\] = useState\(false\);/);
  assert.match(settingsTsx, /<SectionScreen key=\{id\} /, "a section is drawn afresh when another opens, so Advanced is folded again");
  assert.match(sectionsTsx, /Set for the whole install/);
  assert.match(sectionsTsx, /Fixed rules/);
});

test("Reset all asks once before it changes anything", () => {
  const changed = sectionsTsx.slice(sectionsTsx.indexOf("export function ChangedScreen"));
  assert.match(changed, /setAsking\(true\)/);
  assert.match(changed, /asking \?/);
  assert.match(changed, /onClick=\{\(\) => void reset\(changed\)\}/);
});
