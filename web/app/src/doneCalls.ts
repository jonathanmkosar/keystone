// The calls of what was done and its undo (P23-02). The routes are in
// docs/architecture/undo.md, and their shapes in docs/api/openapi.json.

import { useEffect, useSyncExternalStore } from "react";
import { ApiError, call } from "./api";
import { withThing, type DonePage, type Thing } from "./doneWords";
import { onEnd } from "./turns";

const path = "/api/v1/done";

export async function listDone(chat = "", before = 0): Promise<DonePage> {
  const q = new URLSearchParams();
  if (chat) q.set("chat", chat);
  if (before) q.set("before", String(before));
  const data = (await call("GET", `${path}${q.size ? `?${q}` : ""}`)) as Partial<DonePage> | undefined;
  if (!Array.isArray(data?.things)) throw new ApiError("not-ready", 200);
  return data as DonePage;
}

/** Undoes one thing. A reply that shows it is told. */
export async function undoThing(id: string): Promise<Thing> {
  const got = (await call("POST", `${path}/${encodeURIComponent(id)}/undo`)) as Thing | undefined;
  if (typeof got?.id !== "string") throw new ApiError("not-ready", 200);
  const kept = byChat.get(got.chat_id);
  if (kept) keep(got.chat_id, withThing(kept, got));
  return got;
}

const none: Thing[] = [];
const byChat = new Map<string, Thing[]>();
const listeners = new Set<() => void>();

function keep(chat: string, things: Thing[]) {
  byChat.set(chat, things);
  listeners.forEach((fn) => fn());
}

/** What was done in a chat: read when it is opened and when a reply ends. */
export function useDoneIn(chat: string): Thing[] {
  useEffect(() => {
    if (!chat) return;
    // A list that cannot be read shows nothing under the replies.
    const read = () => void listDone(chat).then((p) => keep(chat, p.things), () => {});
    read();
    return onEnd((ended) => ended === chat && read());
  }, [chat]);
  return useSyncExternalStore(
    (fn) => {
      listeners.add(fn);
      return () => listeners.delete(fn);
    },
    () => byChat.get(chat) ?? none,
  );
}
