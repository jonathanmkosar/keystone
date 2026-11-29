// What this browser has seen of each chat (P10-14), for the unread dot on
// the side menu's rows and the Recents screen's. It is kept in localStorage
// and never sent to the server: unread here means unread in this browser.
// The rules are sideMenuRules.ts's, tested there.

import { useSyncExternalStore } from "react";
import { markSeen, type Seen } from "./sideMenuRules";

const seenKey = "keystone.seen";
const sinceKey = "keystone.seen.since";

type State = { seen: Seen; since: string };

function read(): State {
  let seen: Seen = {};
  let since = "";
  try {
    const raw = JSON.parse(localStorage.getItem(seenKey) ?? "{}") as unknown;
    if (raw && typeof raw === "object" && !Array.isArray(raw)) {
      for (const [id, at] of Object.entries(raw as Record<string, unknown>)) if (typeof at === "string") seen[id] = at;
    }
    since = localStorage.getItem(sinceKey) ?? "";
    if (since === "") {
      // The first time: everything up to now counts as seen.
      since = new Date().toISOString();
      localStorage.setItem(sinceKey, since);
    }
  } catch {
    // A browser that keeps nothing lights nothing.
    seen = {};
    since = new Date().toISOString();
  }
  return { seen, since };
}

let state: State | null = null;
const listeners = new Set<() => void>();

function current(): State {
  if (!state) state = read();
  return state;
}

function subscribe(fn: () => void): () => void {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

/** Records that the chat was seen with its last message at `active`. */
export function sawChat(id: string, active: string) {
  const now = current();
  const seen = markSeen(now.seen, id, active);
  if (seen === now.seen) return;
  state = { ...now, seen };
  try {
    localStorage.setItem(seenKey, JSON.stringify(seen));
  } catch {
    // Kept for this page only.
  }
  for (const l of listeners) l();
}

/** What this browser has seen, and since when it has kept track. */
export function useSeenChats(): State {
  return useSyncExternalStore(subscribe, current);
}
