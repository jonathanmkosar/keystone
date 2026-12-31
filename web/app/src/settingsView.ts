// What the General settings screen works out from the settings route
// before it draws anything (P11-04): each setting's name and short line, the
// heading it goes under, what a search finds, and how its value reads.
// docs/architecture/settings-screens.md describes it.
//
// This file imports nothing, so Node's own test runner runs it as it is
// (decision 0501), against the real settings/*.json:
// web/app/test/settingsView.test.ts.

/** The fields of a setting this file reads. The route's Setting has them all. */
export type Entry = {
  key: string;
  title?: string;
  summary?: string;
  description: string;
  type: string;
  default: string;
  options: string[];
  scope?: string;
  value: string;
  overridden: boolean;
  changeable: boolean;
  /** "everyday" or "advanced" (P10-18); absent reads as advanced. */
  tier?: string;
};

/**
 * The setting's readable name: the registry's title. A setting added with
 * none still has a name, made from its key, as every setting had before:
 * "chats.search_max_results" reads as "Search max results".
 */
export function titleOf(s: Pick<Entry, "key" | "title">): string {
  if (s.title && s.title.trim() !== "") return s.title;
  const words = s.key.slice(s.key.indexOf(".") + 1).replace(/[._]/g, " ");
  return words.charAt(0).toUpperCase() + words.slice(1);
}

/**
 * The one short line under the name: the registry's summary. A setting
 * added with none shows the first sentence of its description.
 */
export function shortLineOf(s: Pick<Entry, "summary" | "description">): string {
  if (s.summary && s.summary.trim() !== "") return s.summary;
  const d = s.description.trim();
  // A sentence ends at a full stop that a space follows, so "0.5" and
  // "docs/x.md" do not end one.
  const end = d.search(/\.(\s|$)/);
  return end < 0 ? d : d.slice(0, end + 1);
}

// The headings. A setting goes under the heading of the longest prefix of
// its key listed here, so a lane that adds "agents.task_something" lands
// under "Background tasks and sub-agents" with no change to this file. The
// order of the list is the order of the headings on the screen: what a
// person changes most comes first, and what only an install has comes last.
// A key no prefix covers gets a heading made from its first word, after
// these.
const headings: [prefix: string, heading: string][] = [
  ["appearance.", "Appearance"],

  ["chats.", "Chats"],
  ["knowledge.incognito_", "Chats"],
  ["chats.recap", "Finding past chats"],
  ["chats.past_chats_", "Finding past chats"],
  ["chats.search_", "Finding past chats"],
  ["chats.context_", "What a model is sent"],
  ["chats.compact", "Long chats"],
  ["visuals.", "Charts and diagrams"],
  ["voice.", "Dictation"],
  ["styles.", "Styles"],
  ["projects.", "Projects"],
  ["uploads.", "Attached files"],
  ["artifacts.", "Artifacts"],
  ["share.", "Shared links"],
  ["interface.wait_", "While Keystone works"], // P10-12: waiting words and songs
  ["interface.sidebar_", "Side menu"], // P10-14: how many recents it lists
  ["views.", "Views"], // P15-04: which views a person has is the admin's
  ["views.hidden", "Side menu"],
  ["views.order", "Side menu"],
  ["interface.suggestions", "New chat"], // P10-21: the quick buttons under the new chat's composer

  ["routing.", "Models"],
  ["models.", "Models"],

  ["knowledge.", "Knowledge store"],
  ["knowledge.recall", "Recall"],
  ["knowledge.memory", "Memory"],
  ["knowledge.facts_", "Memory"], // P22-06
  ["code.", "Tools"], // P25-01: code an agent runs, sealed off
  ["fixes.", "Memory"], // P27-01: what went wrong, and its fixes
  ["knowledge.embedding", "Search by meaning"],

  ["agents.", "Tools"],
  ["agents.web_", "Web search and pages"],
  ["agents.connector", "Connectors"],
  ["agents.load_tools_", "Connectors"],
  ["agents.google_", "Google"],
  ["agents.mail_", "Google"], // P22-18: mail keeps a chat private
  ["agents.task_", "Background tasks and sub-agents"],
  ["agents.subagent", "Background tasks and sub-agents"],
  ["agents.pause", "Background tasks and sub-agents"],
  ["agents.unattended_", "Background tasks and sub-agents"],
  ["agents.research_", "Research"],
  ["agents.schedule", "Scheduled tasks"],
  ["agents.time_zone", "Scheduled tasks"],
  ["interface.scheduled_", "Scheduled tasks"], // decision 1013: how long the pause notice stays on Scheduled
  ["agents.wiki_", "Wiki jobs"],
  ["agents.approval", "Approvals"], // P10-18: the Approvals section's own rows
  ["agents.mandate", "Approvals"], // P23-03: a request is its own approval
  ["agents.step_review", "Approvals"], // P10-31: Keystone's own review of a step, and its limits
  ["uploads.image_max_edge", "Photo size"], // P10-18: Models and thinking, when the photo-size lane lands
  ["uploads.image_quality", "Photo size"],
  ["weather.", "Weather"],
  ["web.", "Web search and pages"],
  ["connectors.", "Connectors"],
  ["research.", "Research"],
  ["location.", "Location"],
  ["router.", "Auto"],
  ["chats.default_model", "Models"], // P10-18: which model answers, and how long and hard it may think
  ["chats.turn_", "Models"],
  ["interface.", "Appearance"], // P10-18: how the interface behaves, such as Ctrl+F in a chat

  ["brief.", "Morning brief"], // P22-09
  ["signals.", "Morning brief"], // P22-10: the mail and calendar it is written from
  ["notify.", "Notices on your phone"], // P22-04
  ["money.", "Money"], // P30
  ["usage.", "Usage and spending"],
  ["operations.", "Operations"],

  ["signin.", "Signing in"],
  ["server.", "The server"],
  ["data.", "The server"],
  ["secrets.", "The server"],
  ["test_tenant.", "The server"],
  ["location.sweep_", "The server"], // P10-08: the install's, so Location holds only a person's own
  ["backup.", "Backups"],
  ["chats.import_", "Import from New Keystone"],
  ["chats.test_model_", "The test person"],
  ["fake.", "The test person"],
  ["loadtest.", "The load test"],
  ["budget.", "Token estimates"],
  ["anthropic.", "Model adapters"],
  ["responses.", "Model adapters"],
  ["chat_completions.", "Model adapters"],
];

/** The heading a setting goes under. */
export function headingOf(key: string): string {
  let best = "";
  let heading = "";
  for (const [prefix, h] of headings) {
    if (key.startsWith(prefix) && prefix.length > best.length) {
      best = prefix;
      heading = h;
    }
  }
  if (heading !== "") return heading;
  const first = key.split(".")[0].replace(/_/g, " ");
  return first.charAt(0).toUpperCase() + first.slice(1);
}

export type Group<T> = { heading: string; settings: T[] };

/**
 * Settings under their headings: the headings in the order of the list
 * above, then any others by name, and the settings of each by key, which
 * keeps the ones that belong together side by side. Every setting given is
 * in exactly one group.
 */
export function groupsOf<T extends Pick<Entry, "key">>(settings: T[]): Group<T>[] {
  const order = [...new Set(headings.map(([, h]) => h))];
  const byHeading = new Map<string, T[]>();
  for (const s of settings) {
    const h = headingOf(s.key);
    byHeading.set(h, [...(byHeading.get(h) ?? []), s]);
  }
  const known = order.filter((h) => byHeading.has(h));
  const others = [...byHeading.keys()].filter((h) => !order.includes(h)).sort();
  return [...known, ...others].map((heading) => ({
    heading,
    settings: byHeading.get(heading)!.sort((a, b) => (a.key < b.key ? -1 : a.key > b.key ? 1 : 0)),
  }));
}

/**
 * Whether a search finds a setting. Every word typed must be in its name,
 * its short line, its key or its heading, in any case. A key may be typed
 * with spaces for its dots and underscores. Nothing typed finds everything.
 */
export function found(s: Pick<Entry, "key" | "title" | "summary" | "description">, query: string): boolean {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  if (words.length === 0) return true;
  const hay = [titleOf(s), shortLineOf(s), s.key, s.key.replace(/[._]/g, " "), headingOf(s.key)].join("\n").toLowerCase();
  return words.every((w) => hay.includes(w));
}

/** Which control a setting is changed with. The type and the options alone choose it. */
export type Control = "switch" | "select" | "number" | "duration" | "text" | "long-text";

/** A text longer than this, or of several lines, is edited in a box of several lines. */
const longTextFrom = 60;

export function controlOf(s: Pick<Entry, "type" | "options" | "default" | "value">): Control {
  if (s.type === "bool") return "switch";
  if (s.options.length > 0) return "select";
  if (s.type === "int" || s.type === "float") return "number";
  if (s.type === "duration") return "duration";
  if (s.default.length > longTextFrom || s.value.length > longTextFrom || s.value.includes("\n")) return "long-text";
  return "text";
}

/** How one of a setting's options reads: "this_month" as "This month". What is stored stays the option itself. */
export function optionText(option: string): string {
  const words = option.replace(/_/g, " ");
  return words.charAt(0).toUpperCase() + words.slice(1);
}

/** How a value reads in a line of text: a switch as a word, an option in plain words, nothing as "Empty", a long text cut short. */
export function valueText(s: Pick<Entry, "type" | "options">, value: string, most = 48): string {
  if (s.type === "bool") return value === "true" ? "On" : "Off";
  if (s.options.includes(value)) return optionText(value);
  const one = value.replace(/\s+/g, " ").trim();
  if (one === "") return "Empty";
  const chars = [...one];
  return chars.length > most ? chars.slice(0, most - 1).join("").trimEnd() + "…" : one;
}

/** What a value's control accepts, said in a few words under it. */
export function formatHint(s: Pick<Entry, "type" | "options">): string {
  if (s.options.length > 0) return "";
  if (s.type === "int") return "A whole number.";
  if (s.type === "float") return "A number.";
  if (s.type === "duration") return "A length of time, such as 30s, 5m or 1h.";
  return "";
}

/**
 * Whether a setting is marked Changed: the person has a value of their own
 * and it is not the default's. A stored value that equals the default, such
 * as a theme chosen so that it follows the person to another browser, reads
 * as it would with nothing stored, so it carries no mark.
 */
export function isChanged(s: Pick<Entry, "overridden" | "value" | "default">): boolean {
  return s.overridden && s.value !== s.default;
}

/**
 * What a setting's row shows while it is closed: its name, its one short
 * line and its value. The long explanation is not here; it is in moreOf.
 */
export type Row = {
  key: string;
  title: string;
  line: string;
  control: Control;
  /** A switch the person may change is flipped where it is. Every other value is opened first. */
  flips: boolean;
  /**
   * The value in a few words. A long text has none here: its first words
   * say little and push the name onto two lines on a phone, so it is read
   * and changed once the row is opened.
   */
  value: string;
  /** The value is the person's own and not the default. */
  changed: boolean;
};

export function rowOf(s: Entry): Row {
  const control = controlOf(s);
  return {
    key: s.key,
    title: titleOf(s),
    line: shortLineOf(s),
    control,
    flips: control === "switch" && s.changeable,
    value: control === "long-text" ? "" : valueText(s, s.value, 28),
    changed: isChanged(s),
  };
}

/** What a row adds once it is opened: the whole explanation, and the facts. */
export type More = {
  /**
   * The registry's description, whole; empty when the description is the
   * short line itself, which the row already shows, so it is not said twice.
   */
  about: string;
  /** What the box takes, when that is not plain. */
  hint: string;
  /** There is a box to change the value in: the setting is the person's, and not a switch, which is in the row. */
  editable: boolean;
  /** Who sets it, for a setting that is not the person's to change. */
  who: string;
  /** A value the person cannot change and the row cuts short or leaves out, whole: with no box, this is where it is read. */
  text: string;
  /** The default, as a value reads. */
  default: string;
  /** The value is the person's own, so it can go back to the default. */
  canReset: boolean;
  key: string;
};

export function moreOf(s: Entry): More {
  return {
    about: s.description.trim() === shortLineOf(s).trim() ? "" : s.description,
    hint: s.changeable ? formatHint(s) : "",
    editable: s.changeable && controlOf(s) !== "switch",
    who: s.changeable ? "" : s.scope === "tenant-admin" ? "The admin sets this for each person." : "The admin sets this for the whole install.",
    text: !s.changeable && rowOf(s).value !== valueText(s, s.value, Infinity) ? s.value : "",
    default: valueText(s, s.default, 120),
    canReset: s.changeable && isChanged(s),
    key: s.key,
  };
}

/** What narrows the list: words typed, one section, and only what was changed. */
export type Filter = { query: string; section: string; onlyChanged: boolean };

/** Whether a setting stays in the list under a filter. An empty filter keeps everything. */
export function keeps(s: Entry, f: Filter): boolean {
  if (f.onlyChanged && !isChanged(s)) return false;
  if (f.section !== "" && headingOf(s.key) !== f.section) return false;
  return found(s, f.query);
}

// Sections (P10-18). Settings is about ten short sections in four groups,
// each showing its everyday settings first and folding the rest behind
// Advanced, with one search across every setting and one list of what the
// person changed. A setting's section follows from its heading above, so a
// lane that adds a key under a known prefix lands in the right section with
// no change here; a heading no section names lands in System and limits.
// Its tier is the registry's own (settings/*.json, "tier"). Decision 0995
// says why; docs/architecture/settings-screens.md describes the screens.

export type SectionId =
  | "profile"
  | "appearance"
  | "chats"
  | "approvals"
  | "thinking"
  | "memory"
  | "tools"
  | "schedules"
  | "connections"
  | "brief"
  | "money"
  | "activity"
  | "system";

/** The icons a section may wear. Each is a name in Icon.tsx. */
export type SectionIcon = "person" | "sun" | "chats" | "approve" | "thinking" | "memory" | "tool" | "scheduled" | "plug" | "today" | "money" | "usage" | "settings";

/**
 * A screen of its own that a section opens: Models and keys, Styles,
 * Connectors and the like. `to` is its path under /settings, or the app's
 * own path for a page outside Settings (`leaves`).
 */
export type SectionPage = { to: string; label: string; line: string; leaves?: boolean };

export type SettingsSection = {
  id: SectionId;
  name: string;
  group: string;
  icon: SectionIcon;
  /** The one line under the section's name. */
  note: string;
  pages: SectionPage[];
};

/** The four groups of the sidebar, in order. */
export const sectionGroups: readonly string[] = ["You", "Chats", "Agents", "Activity"];

/** Every section, in the order of the sidebar. */
export const sections: readonly SettingsSection[] = [
  {
    id: "profile",
    name: "Profile",
    group: "You",
    icon: "person",
    note: "What every model is told about you, where you are, and what an admin account may read of yours.",
    pages: [
      { to: "account", label: "Password and devices", line: "Change your password, and see where you are signed in." },
      { to: "admin-access", label: "Admin access", line: "What an admin account may read of yours." },
    ],
  },
  {
    id: "appearance",
    name: "Appearance",
    group: "You",
    icon: "sun",
    note: "How Keystone looks: the theme, your menus, and how much the side menu lists.",
    pages: [{ to: "menus", label: "Menus", line: "What your menus show, and in what order." }],
  },
  {
    id: "chats",
    name: "Chats and styles",
    group: "Chats",
    icon: "chats",
    note: "How chats are named, written, drawn, dictated, found again and shared.",
    pages: [
      { to: "styles", label: "Styles", line: "The styles a chat can be written in, and your own." },
      { to: "sharing", label: "Shared links", line: "The chats you have shared, and their links." },
    ],
  },
  {
    id: "approvals",
    name: "Approvals",
    group: "Chats",
    icon: "approve",
    note: "What a tool may do without asking you first.",
    pages: [],
  },
  {
    id: "thinking",
    name: "Models and thinking",
    group: "Chats",
    icon: "thinking",
    note: "Which model answers, how much it may write and think, and how big a photo it is sent.",
    pages: [
      { to: "models", label: "Models and keys", line: "The models you can pick, and the keys they use." },
      { to: "photos", label: "Photo size", line: "How large a photo goes to local and cloud models, with what each costs." },
    ],
  },
  {
    id: "memory",
    name: "Memory and knowledge",
    group: "Chats",
    icon: "memory",
    note: "What Keystone remembers from chats, what it recalls, and the knowledge store and projects it reads.",
    pages: [{ to: "/memory", label: "Memory", line: "What Keystone remembers, page by page.", leaves: true }],
  },
  {
    id: "tools",
    name: "Tools and research",
    group: "Agents",
    icon: "tool",
    note: "Skills, hooks, background tasks, sub-agents and research.",
    pages: [{ to: "/skills", label: "Skills and hooks", line: "How you want work done, and your own checks.", leaves: true }],
  },
  {
    id: "schedules",
    name: "Scheduled tasks",
    group: "Agents",
    icon: "scheduled",
    note: "When scheduled tasks run, in which time zone, and what each run may spend.",
    pages: [{ to: "/scheduled", label: "Your scheduled tasks", line: "Make, change and pause them.", leaves: true }],
  },
  {
    id: "connections",
    name: "Connectors and web search",
    group: "Agents",
    icon: "plug",
    note: "The services Keystone reaches for you, the weather, and where it searches the web.",
    pages: [
      { to: "connectors", label: "Connectors", line: "Google and the other services Keystone reaches for you." },
      { to: "web-search", label: "Web search", line: "Your search providers, and the admin's you get." },
    ],
  },
  {
    id: "brief",
    name: "Morning brief and notices",
    group: "Activity",
    icon: "today",
    note: "When your brief is written, what it listens for, and what your phone is told.",
    pages: [{ to: "/brief", label: "Today", line: "Your morning brief, goals and promises.", leaves: true }],
  },
  {
    id: "money",
    name: "Money",
    group: "Activity",
    icon: "money",
    note: "How often your accounts are read, and which models may read them.",
    pages: [{ to: "/money", label: "Money", line: "Your spending, accounts and budgets.", leaves: true }],
  },
  {
    id: "activity",
    name: "Usage and operations",
    group: "Activity",
    icon: "usage",
    note: "What your model calls cost, and what Keystone has been doing.",
    pages: [
      { to: "usage", label: "Usage", line: "What your model calls cost this month." },
      { to: "/operations", label: "Operations", line: "Health, tasks and traces.", leaves: true },
    ],
  },
  {
    id: "system",
    name: "System and limits",
    group: "Activity",
    icon: "settings",
    note: "Any setting of yours no other section holds, what is set for the whole install, and the fixed rules no setting turns off.",
    pages: [],
  },
];

/** The section of each heading. A heading not named here is System and limits'. */
const headingSections: Record<string, SectionId> = {
  Appearance: "appearance",
  "Side menu": "appearance",
  Location: "profile",
  Chats: "chats",
  "Finding past chats": "chats",
  "What a model is sent": "chats",
  "Long chats": "chats",
  "Charts and diagrams": "chats",
  Dictation: "chats",
  Styles: "chats",
  "Attached files": "chats",
  Artifacts: "chats",
  "Shared links": "chats",
  "While Keystone works": "chats",
  "New chat": "chats",
  Approvals: "approvals",
  Models: "thinking",
  Auto: "thinking",
  "Photo size": "thinking",
  "Knowledge store": "memory",
  Recall: "memory",
  Memory: "memory",
  "Search by meaning": "memory",
  Projects: "memory",
  "Wiki jobs": "memory",
  Tools: "tools",
  "Background tasks and sub-agents": "tools",
  Research: "tools",
  "Scheduled tasks": "schedules",
  Connectors: "connections",
  "Web search and pages": "connections",
  Google: "connections",
  Weather: "connections",
  "Morning brief": "brief",
  "Notices on your phone": "brief",
  Money: "money",
  "Usage and spending": "activity",
  Operations: "activity",
};

/** The section a heading belongs to. */
export function sectionOfHeading(heading: string): SectionId {
  return headingSections[heading] ?? "system";
}

/** The section a setting belongs to, by its key. */
export function sectionOf(key: string): SectionId {
  return sectionOfHeading(headingOf(key));
}

export function sectionById(id: string): SettingsSection | undefined {
  return sections.find((s) => s.id === id);
}

export function sectionName(id: string): string {
  return sectionById(id)?.name ?? "";
}

/** The sections of one group of the sidebar. */
export function sectionsIn(group: string): SettingsSection[] {
  return sections.filter((s) => s.group === group);
}

/** Settings no section lists as a row, because a section draws them its own way: the theme is the Appearance tiles (decision 0978), and what the menus hide and their order are the Menus page (P15-04). */
export const drawnApart: readonly string[] = ["appearance.theme", "views.hidden", "views.order"];

export function inSections(key: string): boolean {
  return !drawnApart.includes(key);
}

/**
 * Where a setting is shown: one of the person's own in its section, and one
 * they cannot change in System and limits, under Set for the whole install.
 */
export function placeOf(s: Pick<Entry, "key" | "changeable">): SectionId {
  return s.changeable ? sectionOf(s.key) : "system";
}

export type Tier = "everyday" | "advanced";

/** A setting's tier: everyday when the registry says so and it is the person's to change; advanced otherwise. */
export function tierOf(s: Pick<Entry, "tier" | "changeable">): Tier {
  return s.changeable && s.tier === "everyday" ? "everyday" : "advanced";
}

/** Where a setting lives, in words: "Chats and styles › Attached files". */
export function crumbOf(s: Pick<Entry, "key" | "changeable">): string {
  const section = sectionName(placeOf(s));
  const heading = headingOf(s.key);
  return heading === section ? section : `${section} › ${heading}`;
}

function byKey<T extends Pick<Entry, "key">>(a: T, b: T): number {
  return a.key < b.key ? -1 : a.key > b.key ? 1 : 0;
}

/** What one section shows. */
export type SectionView<T> = {
  /** The everyday rows, shown first. */
  everyday: T[];
  /** The rest, under their headings, behind Advanced. */
  advanced: Group<T>[];
  advancedCount: number;
  /** The one line on the folded Advanced part: what is inside. */
  preview: string;
  /** How many of the section's settings the person changed. */
  changed: number;
  /** System and limits only: what is set for the whole install, under its headings. */
  install: Group<T>[];
  installCount: number;
};

/** The settings one section shows, all of them or only the changed ones. */
export function sectionView<T extends Entry>(all: T[], id: SectionId, onlyChanged = false): SectionView<T> {
  const listed = all.filter((s) => inSections(s.key));
  const mine = listed.filter((s) => s.changeable && sectionOf(s.key) === id);
  const keep = (s: T) => !onlyChanged || isChanged(s);
  const everyday = groupsOf(mine.filter((s) => tierOf(s) === "everyday" && keep(s))).flatMap((g) => g.settings);
  const advanced = mine.filter((s) => tierOf(s) === "advanced");
  const kept = advanced.filter(keep);
  const install = id === "system" && !onlyChanged ? listed.filter((s) => !s.changeable) : [];
  return {
    everyday,
    advanced: groupsOf(kept),
    advancedCount: kept.length,
    preview: previewOf(advanced),
    changed: mine.filter(isChanged).length,
    install: groupsOf(install),
    installCount: install.length,
  };
}

/**
 * The line on a folded Advanced part: the headings inside it, or, when they
 * are all under one heading, the first few settings' names.
 */
export function previewOf(list: Pick<Entry, "key" | "title">[], most = 6): string {
  if (list.length === 0) return "";
  const groups = groupsOf(list);
  const names = groups.length >= 2 ? groups.map((g) => g.heading) : groups[0]!.settings.map((s) => titleOf(s));
  const shown = names.slice(0, most).join(", ");
  return names.length > most ? `${shown}, and ${names.length - most} more` : shown;
}

/** The words of a search, in lower case. */
export function wordsOf(query: string): string[] {
  return query.toLowerCase().split(/\s+/).filter(Boolean);
}

/**
 * Whether a search finds a setting: every word typed is in its name, its
 * short line, its description, its key, its heading or its section's name.
 * Advanced settings and those set for the whole install are searched too.
 */
export function matchesAll(s: Entry, words: string[]): boolean {
  if (words.length === 0) return false;
  const hay = [titleOf(s), shortLineOf(s), s.description, s.key, s.key.replace(/[._]/g, " "), headingOf(s.key), sectionName(placeOf(s))].join("\n").toLowerCase();
  return words.every((w) => hay.includes(w));
}

/**
 * The line a search result shows: the short line, unless a word was found
 * only in the description; then the part of the description around it.
 */
export function hitLine(s: Pick<Entry, "key" | "title" | "summary" | "description">, words: string[], around = 60): string {
  const line = shortLineOf(s);
  const shown = (titleOf(s) + "\n" + line).toLowerCase();
  const missing = words.filter((w) => !shown.includes(w));
  const d = s.description.replace(/\s+/g, " ").trim();
  const low = d.toLowerCase();
  const found = missing.map((w) => low.indexOf(w)).filter((i) => i >= 0);
  if (found.length === 0) return line;
  const at = Math.min(...found);
  let start = Math.max(0, at - around);
  if (start > 0) start = d.lastIndexOf(" ", start) + 1;
  let end = Math.min(d.length, at + around);
  if (end < d.length) {
    const space = d.indexOf(" ", end);
    end = space < 0 ? d.length : space;
  }
  return (start > 0 ? "…" : "") + d.slice(start, end) + (end < d.length ? "…" : "");
}

/** One search result. */
export type Hit<T> = { setting: T; section: SectionId; crumb: string; tier: Tier; line: string };

/** Every setting a search finds, in the order of the sections, the person's own first, everyday before advanced. */
export function searchSettings<T extends Entry>(all: T[], query: string): Hit<T>[] {
  const words = wordsOf(query);
  if (words.length === 0) return [];
  const order = sections.map((s) => s.id as string);
  const rank = (h: Hit<T>) => (h.setting.changeable ? 0 : 2) + (h.tier === "everyday" ? 0 : 1);
  return all
    .filter((s) => inSections(s.key) && matchesAll(s, words))
    .map((s) => ({ setting: s, section: placeOf(s), crumb: crumbOf(s), tier: tierOf(s), line: hitLine(s, words) }))
    .sort((a, b) => order.indexOf(a.section) - order.indexOf(b.section) || rank(a) - rank(b) || byKey(a.setting, b.setting));
}

/** How many results each section has, for the numbers in the sidebar. */
export function hitCounts<T>(hits: Hit<T>[]): Partial<Record<SectionId, number>> {
  const out: Partial<Record<SectionId, number>> = {};
  for (const h of hits) out[h.section] = (out[h.section] ?? 0) + 1;
  return out;
}

/** A piece of text, lit or not: what a search found is lit. */
export type Piece = { text: string; mark: boolean };

/** Text cut into pieces, each word of the search lit wherever it is, in any case. */
export function marked(text: string, words: string[]): Piece[] {
  const low = text.toLowerCase();
  if (low.length !== text.length || words.length === 0) return text === "" ? [] : [{ text, mark: false }];
  const lit = new Array<boolean>(text.length).fill(false);
  for (const w of words) {
    if (w === "") continue;
    for (let i = low.indexOf(w); i >= 0; i = low.indexOf(w, i + w.length)) lit.fill(true, i, i + w.length);
  }
  const out: Piece[] = [];
  for (let i = 0; i < text.length; i++) {
    const last = out[out.length - 1];
    if (last && last.mark === lit[i]) last.text += text[i];
    else out.push({ text: text[i]!, mark: lit[i]! });
  }
  return out;
}

/**
 * What the person changed: every setting of their own whose value is not
 * the default, in the order of the sections. Settings set for the whole
 * install are not theirs, so they are not listed.
 */
export function changedSettings<T extends Entry>(all: T[]): T[] {
  const order = sections.map((s) => s.id as string);
  return all
    .filter((s) => inSections(s.key) && s.changeable && isChanged(s))
    .sort((a, b) => order.indexOf(sectionOf(a.key)) - order.indexOf(sectionOf(b.key)) || byKey(a, b));
}

/** How many settings each section has changed, for the sidebar. */
export function changedCounts<T extends Entry>(all: T[]): Partial<Record<SectionId, number>> {
  const out: Partial<Record<SectionId, number>> = {};
  for (const s of changedSettings(all)) out[sectionOf(s.key)] = (out[sectionOf(s.key)] ?? 0) + 1;
  return out;
}

/** A change, in words: the default it was, and the value it is now. */
export function changeOf(s: Pick<Entry, "type" | "options" | "default" | "value">): { was: string; now: string } {
  return { was: valueText(s, s.default, 40), now: valueText(s, s.value, 40) };
}

/** The section a screen under /settings belongs to: itself, or the section that opens it. "" for the home and What you changed. */
export function sectionOfScreen(screen: string): SectionId | "" {
  if (sectionById(screen)) return screen as SectionId;
  for (const s of sections) if (s.pages.some((p) => !p.leaves && p.to === screen)) return s.id;
  return "";
}

/** Where a screen's back arrow goes: a page opened from a section goes back to it, everything else to the home. */
export function backOf(screen: string): { to: string; label: string } {
  const section = sectionOfScreen(screen);
  if (section !== "" && section !== screen) return { to: `/settings/${section}`, label: sectionName(section) };
  return { to: "/settings", label: "Settings" };
}

/** Words as an address's anchor has them: "Scheduled tasks" as "scheduled-tasks". */
export function slugOf(text: string): string {
  return text
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-|-$/g, "");
}

/**
 * Where an old /settings/general address goes now that General is gone: its
 * anchor may name a setting's key, an old heading or a section; a key or a
 * heading opens the section that holds it, and anything else the home.
 */
export function generalTarget(hash: string): string {
  let h = hash.replace(/^#/, "").trim();
  try {
    h = decodeURIComponent(h);
  } catch {
    return "/settings";
  }
  if (h === "") return "/settings";
  if (/^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$/.test(h)) return `/settings/${sectionOf(h)}`;
  const slug = slugOf(h);
  const section = sections.find((s) => s.id === slug || slugOf(s.name) === slug);
  if (section) return `/settings/${section.id}`;
  const heading = [...new Set(headings.map(([, name]) => name))].find((name) => slugOf(name) === slug);
  return heading ? `/settings/${sectionOfHeading(heading)}` : "/settings";
}
