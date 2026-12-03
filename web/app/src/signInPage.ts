// Keystone's own sign-in page, the pure part (decision 1016): the letters in
// a person's round, the words of the password's label and of the one theme
// button under the card, and the
// order that button goes through the three themes in. SignIn.tsx draws
// them. (signInWords.ts is another thing: the agent's browser signing in to
// a site.)
//
// This file imports nothing but a type, so Node's own test runner runs it as
// it is (decision 0501): web/app/test/signInPage.test.ts.

import type { ThemeChoice } from "./theme";

/** The order a press of the theme button goes through. Dark leads, as in the design. */
export const themeOrder: readonly ThemeChoice[] = ["dark", "light", "system"];

/** The theme the next press of the button wears: each of the three is two presses away at most. */
export function nextTheme(choice: ThemeChoice): ThemeChoice {
  const at = themeOrder.indexOf(choice);
  return themeOrder[(at + 1) % themeOrder.length];
}

const themeNames: Record<ThemeChoice, string> = { dark: "Dark", light: "Light", system: "System" };

/** What the button says: the theme that is on. */
export function themeButtonText(choice: ThemeChoice): string {
  return `Theme: ${themeNames[choice]}`;
}

/** The button's longer name, for a screen reader and on hover: the theme that is on, and what a press gives. */
export function themeButtonHint(choice: ThemeChoice): string {
  return `Theme: ${themeNames[choice]}. Press for ${themeNames[nextTheme(choice)]}.`;
}

/**
 * The letters in a person's round: the first letters of the first and last
 * words of the name, or the first two letters of a one-word name. The words
 * are split on white space, /\s+/. Until decision 1016 the page split on
 * /s+/, the letter s, so "Dana Example" was one word and gave "DA".
 */
export function initials(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean);
  if (words.length === 0) return "?";
  if (words.length === 1) return [...words[0]].slice(0, 2).join("").toUpperCase();
  return ([...words[0]][0] + [...words[words.length - 1]][0]).toUpperCase();
}

/** The label over the password box: for the chosen person by first name, or plain before anyone is chosen. */
export function passwordLabel(firstName: string): string {
  const first = firstName.trim();
  return first === "" ? "Password" : `Password for ${first}`;
}
