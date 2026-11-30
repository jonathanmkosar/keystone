// The Settings home (P10-16): its groups of rows, the line under each group,
// the three theme tiles, and which screen a path is on. Settings.tsx draws
// it; docs/architecture/settings-screens.md describes it.
//
// This file imports nothing, so Node's own test runner runs it as it is
// (decision 0501): web/app/test/settingsHome.test.ts, which also reads
// Settings.tsx to hold every row to a route and every screen to a row.

/** The icons a row may wear. Each is a name in Icon.tsx. */
export type HomeIcon =
  | "person"
  | "shield"
  | "key"
  | "styles"
  | "approve"
  | "web"
  | "settings"
  | "plug"
  | "mic"
  | "link"
  | "usage"
  | "operations"
  | "photo";

export type HomeRow = {
  /** The screen's path under /settings, as its route names it. */
  to: string;
  label: string;
  icon: HomeIcon;
  /** The row opens a page of its own outside Settings: Operations (decision 0977). */
  leaves?: boolean;
};

export type HomeGroup = {
  name: string;
  /** The small grey line under the group. */
  note: string;
  rows: HomeRow[];
};

/**
 * Every row the home may show. Voice and dictation is offered only once a
 * screen of that path exists (the spec: "where built"); until then its
 * settings are on General, under Dictation (decision 0976).
 */
const allGroups: HomeGroup[] = [
  {
    name: "Account",
    note: "Your profile goes to every model you use. Admin access says what an admin account may read of yours.",
    rows: [
      { to: "profile", label: "Profile", icon: "person" },
      { to: "admin-access", label: "Admin access", icon: "shield" },
    ],
  },
  {
    name: "Chats",
    note: "Which models answer and with whose keys, how they write, what a tool may do without asking, where Keystone searches the web, and how large a photo goes to a model.",
    rows: [
      { to: "models", label: "Models and keys", icon: "key" },
      { to: "styles", label: "Styles", icon: "styles" },
      { to: "approvals", label: "Approvals", icon: "approve" },
      { to: "web-search", label: "Web search", icon: "web" },
      { to: "photos", label: "Photo size", icon: "photo" },
    ],
  },
  {
    name: "App",
    note: "Every setting that is yours to change, the services Keystone reaches for you, and the links you have shared.",
    rows: [
      { to: "general", label: "General", icon: "settings" },
      { to: "connectors", label: "Connectors", icon: "plug" },
      { to: "voice", label: "Voice and dictation", icon: "mic" },
      { to: "sharing", label: "Shared links", icon: "link" },
    ],
  },
  {
    name: "Activity",
    note: "What your model calls cost this month, and what Keystone has been doing.",
    rows: [
      { to: "usage", label: "Usage", icon: "usage" },
      { to: "operations", label: "Operations", icon: "operations", leaves: true },
    ],
  },
];

/**
 * The screens Settings.tsx has a route for, each by its path. The test holds
 * this list and the routes to each other, so a screen added in one place
 * and not the other fails it.
 */
export const builtScreens: readonly string[] = [
  "profile",
  "admin-access",
  "models",
  "styles",
  "approvals",
  "web-search",
  "photos",
  "general",
  "connectors",
  "sharing",
  "usage",
];

/**
 * The groups as the home shows them: a row whose screen is not built is
 * left out. `built` holds the paths Settings has a screen for.
 */
export function homeGroups(built: readonly string[] = builtScreens): HomeGroup[] {
  return allGroups
    .map((g) => ({ ...g, rows: g.rows.filter((r) => r.leaves === true || built.includes(r.to)) }))
    .filter((g) => g.rows.length > 0);
}

/** Every row the home could show, built or not. */
export function everyRow(): HomeRow[] {
  return allGroups.flatMap((g) => g.rows);
}

/** Where a row goes. Operations is a page of its own, wider than Settings. */
export function hrefOf(row: HomeRow): string {
  return row.leaves ? `/${row.to}` : `/settings/${row.to}`;
}

/**
 * The screen a path is on: "connectors" for /settings/connectors/google,
 * and "" for the home itself.
 */
export function screenOf(pathname: string): string {
  const m = /^\/settings(?:\/([^/]*))?/.exec(pathname);
  return m?.[1] ?? "";
}

export type Theme = "light" | "dark" | "system";

/** The Appearance group's three tiles, in the order they are shown. */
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

/** The words of the red row at the foot of the home. */
export const signOutLabel = "Sign out";

/**
 * Settings General does not list, because the home holds them: the theme is
 * the Appearance tiles (decision 0978). Every other setting stays on General.
 */
export const notOnGeneral: readonly string[] = ["appearance.theme"];

/** Whether General lists a setting. */
export function onGeneral(key: string): boolean {
  return !notOnGeneral.includes(key);
}
