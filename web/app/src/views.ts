// The person's views (P15-04), worked out: which parts of Keystone the
// signed-in person has, what their menus draw and in what order, and which
// view a screen is under. GET /api/v1/me/views is the answer it reads; the
// server refuses the routes of a view that is off, and the page only leaves
// them out. Until the answer is read, and when it cannot be, nothing is
// left out: every function here takes undefined and draws everything.
//
// This file imports nothing, so Node's own test runner runs it as it is
// (decision 0501): web/app/test/views.test.ts.
// docs/architecture/views.md describes all of it.

/** One view the person has. */
export type MyView = {
  id: string;
  label: string;
  /** The view whose menu this one is drawn in. Absent means the side menu. */
  parent?: string;
  screens: string[];
  /** It cannot be taken away or hidden: chats and Settings. */
  always: boolean;
  /** The person hid it from their menus. It is still theirs. */
  hidden: boolean;
};

/** One view the person does not have. */
export type OffView = { id: string; label: string; screens: string[] };

export type MyViews = {
  set: string;
  /** In the order the person's menus draw them. */
  views: MyView[];
  off: OffView[];
};

function screensOf(v: unknown): string[] | null {
  return Array.isArray(v) && v.every((s) => typeof s === "string") ? (v as string[]) : null;
}

/** The server's answer, or null when it is not one. */
export function viewsFrom(data: unknown): MyViews | null {
  if (typeof data !== "object" || data === null) return null;
  const d = data as { set?: unknown; views?: unknown; off?: unknown };
  if (typeof d.set !== "string" || !Array.isArray(d.views) || !Array.isArray(d.off)) return null;
  const views: MyView[] = [];
  for (const item of d.views as Record<string, unknown>[]) {
    const screens = screensOf(item?.screens);
    if (typeof item?.id !== "string" || typeof item.label !== "string" || !screens) return null;
    views.push({ id: item.id, label: item.label, parent: typeof item.parent === "string" && item.parent !== "" ? item.parent : undefined, screens, always: item.always === true, hidden: item.hidden === true });
  }
  const off: OffView[] = [];
  for (const item of d.off as Record<string, unknown>[]) {
    const screens = screensOf(item?.screens);
    if (typeof item?.id !== "string" || typeof item.label !== "string" || !screens) return null;
    off.push({ id: item.id, label: item.label, screens });
  }
  return { set: d.set, views, off };
}

/** Whether the person has a view. Only a view the server says is off is not theirs. */
export function hasView(v: MyViews | undefined, id: string): boolean {
  return !v?.off.some((o) => o.id === id);
}

/**
 * The view a screen's path is under: the one with the longest screen path
 * that covers it. "/" covers itself alone.
 */
function viewOfScreen<T extends { screens: string[] }>(list: readonly T[], path: string): T | undefined {
  let best = -1;
  let found: T | undefined;
  for (const v of list) {
    for (const s of v.screens) {
      const covers = path === s || (s !== "/" && path.startsWith(s + "/"));
      if (covers && s.length > best) {
        best = s.length;
        found = v;
      }
    }
  }
  return found;
}

/** The view a path is a screen of, when the person does not have it. */
export function offScreen(v: MyViews | undefined, path: string): OffView | undefined {
  if (!v) return undefined;
  const clean = path.split(/[?#]/)[0]!;
  const all: (OffView | MyView)[] = [...v.views, ...v.off];
  const at = viewOfScreen(all, clean);
  return at && v.off.find((o) => o.id === at.id);
}

/** Whether a menu leaves out the row that opens a path: its view is off, or the person hid it. */
export function leftOut(v: MyViews | undefined, path: string): boolean {
  if (!v) return false;
  if (offScreen(v, path)) return true;
  return viewOfScreen(v.views, path.split(/[?#]/)[0]!)?.hidden === true;
}

/**
 * A menu's places as the person has them: without those that are off or
 * hidden, in the person's order. A place no view names stays, after the rest.
 */
export function placesFor<P extends { to: string }>(places: readonly P[], v: MyViews | undefined): P[] {
  if (!v) return [...places];
  const rank = (p: P) => {
    const i = v.views.findIndex((x) => x.screens.includes(p.to));
    return i < 0 ? v.views.length : i;
  };
  return places.filter((p) => !leftOut(v, p.to)).sort((a, b) => rank(a) - rank(b));
}

/** The views Settings → Menus lists: the side menu's rows, which the person may hide and move, and Settings' own pages, which they may hide. */
export function menuViews(v: MyViews): { side: MyView[]; settings: MyView[] } {
  const named = v.views.filter((x) => !x.always && x.screens.length > 0);
  return { side: named.filter((x) => !x.parent), settings: named.filter((x) => x.parent) };
}

/** views.hidden with one view hidden or shown again, as the setting keeps it. */
export function hiddenWith(v: MyViews, id: string, hide: boolean): string {
  return v.views
    .filter((x) => (x.id === id ? hide : x.hidden))
    .map((x) => x.id)
    .join(",");
}

/** views.order with a side menu row moved up (-1) or down (1), or null when it cannot move. */
export function orderWith(v: MyViews, id: string, by: -1 | 1): string | null {
  const ids = menuViews(v).side.map((x) => x.id);
  const at = ids.indexOf(id);
  const to = at + by;
  if (at < 0 || to < 0 || to >= ids.length) return null;
  [ids[at], ids[to]] = [ids[to]!, ids[at]!];
  return ids.join(",");
}

/** What a screen that is not the person's says in its place. */
export const offWords = {
  title: "This is not part of your Keystone",
  line: (label: string) => `${label} is not switched on for you. Ask the admin if you need it.`,
};
