// The Settings home (P10-16): its groups and rows, every row held to a
// route and every screen to a row, the old addresses still working, the
// three theme tiles, General without the theme, and Sign out calling App's
// own sign-out. The screens are React, which Node does not draw, so the
// parts that are wiring are read from the source, as other tests here do.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import {
  appearanceNote,
  builtScreens,
  everyRow,
  homeGroups,
  hrefOf,
  notOnGeneral,
  onGeneral,
  screenOf,
  signOutLabel,
  themeTiles,
  tilesFor,
  type Theme,
} from "../src/settingsHome.ts";

function source(path: string): string {
  return readFileSync(fileURLToPath(new URL(path, import.meta.url)), "utf8");
}

const settingsTsx = source("../src/Settings.tsx");
const appTsx = source("../src/App.tsx");
const generalTsx = source("../src/GeneralSettings.tsx");
const iconTsx = source("../src/Icon.tsx");
const homeCss = source("../src/settings-home.css");
const viteConfig = source("../vite.config.ts");
const tokens = JSON.parse(source("../../../design/tokens-draft.json")) as { themes: Record<string, Record<string, string>> };

/** The routes under /settings: each path, and whether it only sends elsewhere. */
function routes(): { path: string; to?: string }[] {
  const out: { path: string; to?: string }[] = [];
  for (const m of settingsTsx.matchAll(/<Route path="([^"]+)" element=\{(<[^\n]*?)\} \/>/g)) {
    const to = /<Navigate to="([^"]+)"/.exec(m[2]!)?.[1];
    out.push({ path: m[1]!, to });
  }
  return out;
}

test("the home has the four groups of the spec, in order, each row in its place", () => {
  const shown = homeGroups().map((g) => [g.name, g.rows.map((r) => r.label)]);
  assert.deepEqual(shown, [
    ["Account", ["Profile", "Admin access"]],
    ["Chats", ["Models and keys", "Styles", "Approvals", "Web search", "Photo size"]],
    ["App", ["General", "Connectors", "Shared links"]],
    ["Activity", ["Usage", "Operations"]],
  ]);
  for (const g of homeGroups()) assert.ok(g.note.length > 0 && g.note.endsWith("."), `${g.name} has a grey line under it`);
});

test("Voice and dictation is a row only once a screen of that path is built", () => {
  assert.ok(!builtScreens.includes("voice"));
  assert.ok(!homeGroups().flatMap((g) => g.rows).some((r) => r.to === "voice"));
  const app = homeGroups([...builtScreens, "voice"]).find((g) => g.name === "App");
  assert.deepEqual(
    app?.rows.map((r) => r.label),
    ["General", "Connectors", "Voice and dictation", "Shared links"],
  );
});

test("a group with no built row is left out, and a row that leaves Settings always shows", () => {
  const groups = homeGroups([]);
  assert.deepEqual(
    groups.map((g) => [g.name, g.rows.map((r) => r.to)]),
    [["Activity", ["operations"]]],
  );
});

test("every row opens a route of Settings, and every screen has a row", () => {
  const all = routes();
  const screens = all.filter((r) => r.to === undefined).map((r) => r.path);
  // connectors/google is the Connectors screen with Google at its top.
  const own = screens.filter((p) => !p.includes("/") && p !== "*");
  assert.deepEqual([...own].sort(), [...builtScreens].sort(), "builtScreens is the list of screen routes");
  for (const row of homeGroups().flatMap((g) => g.rows)) {
    if (row.leaves) continue;
    assert.ok(screens.includes(row.to), `the ${row.label} row has a route`);
    assert.equal(hrefOf(row), `/settings/${row.to}`);
  }
});

test("every address that worked before P10-16 still does", () => {
  const paths = routes().map((r) => r.path);
  for (const p of [
    "profile",
    "appearance",
    "models",
    "general",
    "connectors",
    "connectors/google",
    "web-search",
    "styles",
    "approvals",
    "usage",
    "sharing",
    "admin-access",
    "spend",
    "operations",
  ]) {
    assert.ok(paths.includes(p), `/settings/${p} has a route`);
  }
  const to = Object.fromEntries(routes().map((r) => [r.path, r.to]));
  assert.equal(to["appearance"], "/settings", "/settings/appearance goes to the home, which holds the tiles");
  assert.equal(to["spend"], "/settings/usage");
  assert.equal(to["operations"], "/operations");
  assert.equal(to["*"], "/settings");
  assert.match(settingsTsx, /<Route index element=\{<Pick \/>\} \/>/, "/settings itself is the home, not a jump to Profile");
});

test("Operations leaves for its own page, the one its old route sent to", () => {
  const ops = everyRow().find((r) => r.to === "operations");
  assert.ok(ops?.leaves);
  assert.equal(hrefOf(ops!), "/operations");
});

test("the tab row and the Appearance screen are gone", () => {
  assert.doesNotMatch(settingsTsx, /set-tabs|set-tab"/);
  assert.doesNotMatch(settingsTsx, /function Appearance\b/);
  assert.doesNotMatch(settingsTsx, /ThemeSwitch/);
});

test("a screen has a back arrow to the home", () => {
  assert.match(settingsTsx, /<Link to="\/settings" className="set-back">\s*<Icon name="back"/);
  assert.match(iconTsx, /^\s+back:/m);
  assert.match(homeCss, /@container \(min-width: \d+px\)[\s\S]*\.set-back \{\s*display: none;/, "with room the list is beside the screen, so there is no back arrow");
});

test("screenOf names the screen a path is on", () => {
  assert.equal(screenOf("/settings"), "");
  assert.equal(screenOf("/settings/"), "");
  assert.equal(screenOf("/settings/general"), "general");
  assert.equal(screenOf("/settings/connectors/google"), "connectors");
  assert.equal(screenOf("/chats/1"), "");
});

test("every row's icon is drawn by Icon.tsx", () => {
  for (const row of [...everyRow(), { icon: "signout", label: signOutLabel }]) {
    assert.match(iconTsx, new RegExp(`^\\s+${row.icon}:`, "m"), `${row.label} wears ${row.icon}`);
  }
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
    const lit = tilesFor(choice).filter((t) => t.chosen);
    assert.deepEqual(
      lit.map((t) => t.value),
      [choice],
    );
  }
  assert.match(appearanceNote, /follows your device/);
});

test("a tile wears and keeps the theme as the theme switch did: App's chooseTheme", () => {
  assert.match(settingsTsx, /<ThemeTiles choice=\{theme\} onChoose=\{onTheme\} \/>/);
  assert.match(settingsTsx, /onClick=\{\(\) => onChoose\(t\.value\)\}/);
  assert.match(settingsTsx, /role="radio"\s+aria-checked=\{t\.chosen\}/);
  assert.match(appTsx, /<Settings [^\n]*theme=\{theme\} onTheme=\{chooseTheme\}/);
  // chooseTheme wears the choice and keeps it as the person's appearance.theme.
  assert.match(appTsx, /const chooseTheme = useCallback\(\s*\(choice: ThemeChoice\) => \{\s*setTheme\(choice\);\s*setSetting\(themeSetting, choice\)/);
});

test("a tile draws its theme from that theme's own tokens, and the chosen one is outlined in copper", () => {
  assert.match(viteConfig, /--\$\{t\}-\$\{name\}/, "the build writes --light-* and --dark-* beside the page's tokens");
  const used = [...homeCss.matchAll(/var\(--(light|dark)-([a-z0-9]+)\)/g)];
  assert.ok(used.length >= 8);
  for (const [, theme, name] of used) assert.ok(tokens.themes[theme!]?.[name!] !== undefined, `--${theme}-${name} is a token`);
  assert.match(homeCss, /\.set-tile\.is-on \.set-tile-art \{\s*box-shadow: 0 0 0 2px var\(--accent\);/);
  assert.match(homeCss, /\.set-tile\.is-on \.set-tile-label \{\s*color: var\(--accent\);/);
  assert.doesNotMatch(homeCss, /#[0-9a-fA-F]{3,8}\b/, "no colour written by hand");
});

test("General no longer lists the theme, and lists every other setting", () => {
  assert.deepEqual(notOnGeneral, ["appearance.theme"]);
  assert.equal(onGeneral("appearance.theme"), false);
  assert.equal(onGeneral("interface.wait_sound"), true);
  assert.match(generalTsx, /read\.filter\(\(s\) => onGeneral\(s\.key\)\)/);
  assert.doesNotMatch(generalTsx, /appearance\.theme|onThemeKept|ThemeChoice/);
});

test("Sign out is a red row at the foot of the home that calls App's own sign-out", () => {
  assert.equal(signOutLabel, "Sign out");
  assert.match(settingsTsx, /className="set-list-row set-signout" onClick=\{onSignOut\}/);
  // It is the last thing on the home.
  const home = settingsTsx.slice(settingsTsx.indexOf("function Home("), settingsTsx.indexOf("function Group("));
  assert.ok(home.lastIndexOf("set-signout") > home.lastIndexOf("<Group "), "Sign out comes after every group");
  assert.match(homeCss, /\.set-signout,\s*\.set-signout \.set-list-icon \{\s*color: var\(--err\);/);
  // The same function the sidebar's sign-out called (P10-14 takes that button away).
  assert.match(appTsx, /<Settings [^\n]*onSignOut=\{leave\}/);
  assert.match(appTsx, /const leave = useCallback\(async \(\) => \{\s*try \{\s*await signOut\(\);/);
});
