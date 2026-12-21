// The signed-in person's views, read from the server and kept outside the
// screens, as projectStore.ts keeps the projects (P15-04). They are read at
// sign-in, and again when the person comes back to the window, so an
// admin's change is drawn without a reload. A read that fails leaves what
// is drawn as it was: the server refuses what is off either way.
// views.ts works out what is drawn; docs/architecture/views.md.

import { useEffect, useSyncExternalStore } from "react";
import { call, resetSetting, setSetting } from "./api";
import { hasView, viewsFrom, type MyViews } from "./views";

let mine: MyViews | undefined;
let asked = 0; // the newest read; an older one that answers late is dropped
const listeners = new Set<() => void>();

function keep(v: MyViews | undefined) {
  if (JSON.stringify(v) === JSON.stringify(mine)) return; // nothing is drawn again for the same answer
  mine = v;
  for (const l of listeners) l();
}

function subscribe(fn: () => void): () => void {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

/** Reads the person's views again. */
export async function refreshViews(): Promise<void> {
  const turn = ++asked;
  try {
    const got = viewsFrom(await call("GET", "/api/v1/me/views"));
    if (turn === asked && got) keep(got);
  } catch {
    // What is drawn stays.
  }
}

/** Reads the views while a person is signed in, and forgets them when nobody is. App.tsx calls it once. */
export function useViewsOf(signedIn: boolean) {
  useEffect(() => {
    if (!signedIn) return;
    void refreshViews();
    const back = () => {
      if (document.visibilityState === "visible") void refreshViews();
    };
    document.addEventListener("visibilitychange", back);
    return () => {
      document.removeEventListener("visibilitychange", back);
      asked++;
      keep(undefined);
    };
  }, [signedIn]);
}

/** The person's views, or undefined until they are read. */
export function useViews(): MyViews | undefined {
  return useSyncExternalStore(subscribe, () => mine);
}

/** Whether the person has a view. True until the views are read. */
export function useHasView(id: string): boolean {
  return hasView(useViews(), id);
}

/** The same, outside a screen: whether a view's routes are worth calling. */
export function viewIsOn(id: string): boolean {
  return hasView(mine, id);
}

/** Keeps one of the person's own two settings, views.hidden or views.order, and reads the views again. Nothing chosen goes back to the default. */
export async function keepMenus(key: "views.hidden" | "views.order", value: string): Promise<void> {
  if (value === "") await resetSetting(key);
  else await setSetting(key, value);
  await refreshViews();
}
