// Keystone's own sign-in page (decision 1016): the one theme button reaches
// all three themes and says which is on, the password's label uses the
// first name, the round avatar has the initials, split on white space, and
// the page is drawn as the owner's board has it. The page is React, which Node does not draw, so
// what it is made of is read from the source, as other tests here do.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { initials, nextTheme, passwordLabel, themeButtonHint, themeButtonText, themeOrder } from "../src/signInPage.ts";
import { firstName } from "../src/composerSheet.ts";

function source(path: string): string {
  return readFileSync(fileURLToPath(new URL(path, import.meta.url)), "utf8");
}

const page = source("../src/SignIn.tsx");
const css = source("../src/signin-page.css");

/** The body of one rule of the stylesheet. */
function rule(selector: string): string {
  const at = css.indexOf(`\n${selector} {`);
  assert.notEqual(at, -1, `${selector} has a rule`);
  return css.slice(at, css.indexOf("}", at));
}

test("one press after another wears each of the three themes and comes back", () => {
  assert.deepEqual([...themeOrder].sort(), ["dark", "light", "system"]);
  for (const start of themeOrder) {
    const seen = [start, nextTheme(start), nextTheme(nextTheme(start))];
    assert.deepEqual([...seen].sort(), ["dark", "light", "system"], `from ${start}, two presses reach the other two`);
    assert.equal(nextTheme(seen[2]), start, "the third press is back where it began");
  }
  assert.equal(nextTheme("dark"), "light");
  assert.equal(nextTheme("light"), "system");
  assert.equal(nextTheme("system"), "dark");
});

test("the theme button says the theme that is on, and what a press gives", () => {
  assert.equal(themeButtonText("dark"), "Theme: Dark");
  assert.equal(themeButtonText("light"), "Theme: Light");
  assert.equal(themeButtonText("system"), "Theme: System");
  assert.equal(themeButtonHint("dark"), "Theme: Dark. Press for Light.");
  assert.equal(themeButtonHint("light"), "Theme: Light. Press for System.");
  assert.equal(themeButtonHint("system"), "Theme: System. Press for Dark.");
  for (const t of themeOrder) assert.ok(themeButtonHint(t).startsWith(themeButtonText(t)), "the longer name starts with the words on the button");
});

test("the password's label uses the first name", () => {
  assert.equal(passwordLabel(firstName("Dana Example")), "Password for Dana");
  assert.equal(passwordLabel(firstName("  Sam  Example Two ")), "Password for Sam");
  assert.equal(passwordLabel(firstName("Avery")), "Password for Avery");
  assert.equal(passwordLabel(""), "Password", "before anyone is chosen");
  assert.equal(passwordLabel(firstName("   ")), "Password");
});

test("the round holds the initials of a two-word name, split on white space and not on the letter s", () => {
  // The page split a name on /s+/, the letter s, where /\s+/ was meant, so
  // "Dana Example" was one word and gave "DA", and "Jess Example" was cut
  // at its s's. Split on white space, each gives its two initials.
  assert.equal(initials("Dana Example"), "DE");
  assert.equal(initials("Jess Example"), "JE");
  assert.equal(initials("Sam Stone"), "SS");
  assert.equal(initials("tess  example"), "TE", "more than one space");
  assert.equal(initials("Ross\tExample"), "RE", "a tab");
  assert.equal(initials("  Avery Middle Example  "), "AE", "the first and last words");
  assert.equal(initials("Avery"), "AV", "a one-word name gives its first two letters");
  assert.equal(initials(""), "?");
  assert.equal(initials("   "), "?");
  assert.notEqual("Dana Example".trim().split(/s+/).length, 2, "the old split did not see the space");
  assert.doesNotMatch(page, /function initials/, "the page uses signInPage.ts's");
  assert.doesNotMatch(source("../src/signInPage.ts"), /split\(\/s\+\//, "no split on the letter s");
  assert.match(source("../src/signInPage.ts"), /split\(\/\\s\+\/\)/);
  assert.match(page, /<span className="si-avatar" aria-hidden="true">\s+\{initials\(p\.name\)\}/);
});

test("the page is the board's: the arch on the card, the wordmark inside it, a tick on the chosen person, one theme button under it", () => {
  assert.match(page, /<div className="si-arch">\s+<Arch \/>\s+<\/div>\s+<div className="si-card">\s+<div className="si-wordmark">Keystone<\/div>/);
  assert.match(page, /\{on && \(\s+<span className="si-tick" aria-hidden="true">\s+<Icon name="check"/);
  assert.match(page, /passwordLabel\(person \? firstName\(person\.name\) : ""\)/);
  assert.match(page, /className="si-theme" aria-label=\{themeButtonHint\(theme\)\} title=\{themeButtonHint\(theme\)\} onClick=\{\(\) => onTheme\(nextTheme\(theme\)\)\}/);
  assert.doesNotMatch(page, /ThemeSwitch/, "the three-way switch is not inside the card");
  // Every state of the page has the theme button: the card takes the theme.
  assert.equal(page.match(/<Card theme=\{theme\} onTheme=\{onTheme\}>/g)?.length, 4);
  assert.match(page, /role="radiogroup" aria-label="Who is signing in"/);
  assert.match(page, /role="radio"\s+aria-checked=\{on\}/);
  assert.match(page, /autoComplete="current-password"/);
});

test("the wordmark has the double copper rule under it, the avatars are round and serif, and every colour is a token", () => {
  assert.match(rule(".si-wordmark"), /border-bottom: 3px double var\(--c2\);/);
  assert.doesNotMatch(rule(".si-card"), /double/, "one rule on the card, under the wordmark");
  assert.match(rule(".si-card"), /border-radius: 0 0 16px 16px;/);
  assert.match(rule(".si-avatar"), /border-radius: 50%;/);
  assert.match(rule(".si-avatar"), /font: 600 13px\/1 var\(--font-serif\);/);
  assert.match(rule(".si-avatar"), /background: var\(--key\);/);
  assert.match(rule(".si-tick"), /color: var\(--accent\);/);
  assert.match(rule(".si-stack"), /max-width: 400px;/, "the arch and the card are 400 pixels wide at most");
  // The arch is Mark.tsx's, placed and faded by chat.css for the new chat
  // screen; here it is in the page's flow at full strength.
  const arch = rule(".si-arch .start-arch");
  assert.match(arch, /position: static;/);
  assert.match(arch, /width: 100%;/);
  assert.match(arch, /opacity: 1;/);
  assert.match(arch, /transform: none;/);
  assert.match(source("../src/Mark.tsx"), /<svg className="start-arch" viewBox="-360 -350 720 350"/, "Arch is drawn as the new chat screen has it");
  assert.match(source("../src/chat.css"), /\n\.start-arch \{\n  position: absolute;/, "and chat.css still places it there");
  assert.doesNotMatch(css, /#[0-9a-fA-F]{3,8}\b/, "no colour written by hand");
  assert.match(rule(".si-card .si-input"), /font-size: 16px;/, "a phone does not zoom in on the password box");
});

test("the square avatar's rules are gone from the shared stylesheet, and nothing else drew them", () => {
  const shared = source("../src/styles.css");
  assert.doesNotMatch(shared, /\n\.avatar \{/);
  assert.doesNotMatch(shared, /\.person-option/);
  for (const file of ["AccessPage.tsx", "SetupPage.tsx", "AdminApp.tsx", "SideMenu.tsx"]) {
    assert.doesNotMatch(source(`../src/${file}`), /className="(avatar|person-option|person-name|people)"/, `${file} does not use them`);
  }
});
