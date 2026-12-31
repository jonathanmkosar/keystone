// The frame of Settings (P10-16, P10-18): its routes, which screen a path is
// on, the three theme tiles of Appearance, and Sign out. The sections and
// what each shows are in settingsView.ts. Settings.tsx draws them;
// docs/architecture/settings-screens.md describes them.
//
// This file imports nothing, so Node's own test runner runs it as it is
// (decision 0501): web/app/test/settingsHome.test.ts, which also reads
// Settings.tsx to hold every route to a section or a page and every section
// to a route.

/** The sections, each a route under /settings: the ids of settingsView.ts's sections, held to them by the test. */
export const sectionScreens: readonly string[] = [
  "profile",
  "appearance",
  "chats",
  "approvals",
  "thinking",
  "memory",
  "tools",
  "schedules",
  "connections",
  "brief",
  "money",
  "activity",
  "system",
];

/** The pages of their own a section opens, each a route under /settings. */
export const pageScreens: readonly string[] = ["account", "menus", "models", "photos", "styles", "web-search", "connectors", "usage", "sharing", "admin-access"];

/** Every screen Settings.tsx has a route for: the sections, What you changed, and the pages. */
export const builtScreens: readonly string[] = [...sectionScreens, "changed", ...pageScreens];

/**
 * Old addresses that send elsewhere. /settings/general, the one long page
 * the sections replaced, goes to the section its anchor names
 * (generalTarget in settingsView.ts).
 */
export const oldAddresses: Readonly<Record<string, string>> = {
  spend: "/settings/usage",
  operations: "/operations",
  skills: "/skills", // a place of the side menu since decision 1098
  hooks: "/skills/hooks",
};

/**
 * The screen a path is on: "connectors" for /settings/connectors/google,
 * and "" for the home itself.
 */
export function screenOf(pathname: string): string {
  const m = /^\/settings(?:\/([^/]*))?/.exec(pathname);
  return m?.[1] ?? "";
}

/** From this width a computer's / goes to the search. Narrower is a phone's, where the sections drill down. */
export const computerWidth = 761;

export type Theme = "light" | "dark" | "system";

/** The Appearance section's three tiles, in the order they are shown. */
export const themeTiles: readonly { value: Theme; label: string }[] = [
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
  { value: "system", label: "System" },
];

export const appearanceNote =
  "Dark is copper and ivory on basalt. Light is copper on limestone. System follows your device. The choice is kept with your settings, so it follows you to another browser.";

/** What the tiles say for a choice: which one is chosen, and only that one. */
export function tilesFor(choice: Theme): { value: Theme; label: string; chosen: boolean }[] {
  return themeTiles.map((t) => ({ ...t, chosen: t.value === choice }));
}

/** The words of the red row at the foot of the sidebar. */
export const signOutLabel = "Sign out";
