// The calls of the Memory screen and of incognito chats (P6-07). The routes
// are in docs/architecture/memory-screens.md, and their shapes in
// docs/api/openapi.json. Kept apart from api.ts so the two can change
// without touching each other.

import { ApiError, call, errorFrom, type OpenChat } from "./api";
import { base64, savedName, sealedStart } from "./copyWords";
import type { AlsoRead, ImportDone } from "./memoryPages";

/** Where the person's own Waymarks opens inside Keystone (P12-06), or "" when Keystone runs none for them. */
export async function ownWaymarks(): Promise<string> {
  const got = (await call("GET", "/api/v1/waymarks")) as { open?: unknown } | null;
  return typeof got?.open === "string" ? got.open : "";
}

export type MemoryStore = {
  /** none, built-in or waymarks. */
  adapter: string;
  /** Forgetting takes a source out of the store. When false, Keystone withdraws it. */
  can_remove: boolean;
  /** The store takes new sources, so kept and corrected facts can be put back. */
  can_add: boolean;
  /** The store takes a page the person writes or brings in, and removes one. */
  can_write_pages: boolean;
  /** The person can mark a group normal or sensitive from here (P6-11). */
  can_label?: boolean;
  /** What forgetting does in this store, for a person. */
  note: string;
  unavailable?: string;
  /** The other stores chats read beside this one (P28-03). */
  also?: AlsoRead[];
};

export type Remembered = {
  source_id: string;
  chat_id: string;
  chat_title: string;
  chat_gone: boolean;
  /** It came with a copy of a memory, and not from a chat here (P28-01). */
  brought?: boolean;
  turn_id: string;
  facts: string[];
  added: string;
  /** The facts among them that are no longer so, and what is so instead (P22-06). */
  old?: OldFact[];
};

export type OldFact = { id: number; fact: string; until: string; now: string };

export type MemoryPage = { id: string; path: string; title: string; kind?: string; summary?: string; updated?: string };

/** One page, whole (P6-09): its opening line apart from the rest of its words. */
export type MemoryPageView = {
  id: string;
  space: string;
  sensitive: boolean;
  path: string;
  title: string;
  kind?: string;
  summary: string;
  body: string;
  updated?: string;
  sources: number;
  can_change: boolean;
};

export type MemoryDraft = { title: string; summary: string; body: string };

export type MemorySpace = {
  name: string;
  sensitive: boolean;
  memories: Remembered[];
  pages: MemoryPage[];
  more_pages: number;
};

export type MemoryOverview = {
  store: MemoryStore;
  profile: string;
  map: string;
  spaces: MemorySpace[];
  more: number;
};

export type MemoryChange = {
  change: { source_id: string; removed: boolean; new_source_id?: string; facts: string[]; space: string; sensitive: boolean };
  profile_changed: boolean;
  note: string;
};

const memoryPath = "/api/v1/memory";
const chatPath = (id: string) => `/api/v1/chats/${encodeURIComponent(id)}`;

function overviewFrom(data: unknown): MemoryOverview {
  const d = (data ?? {}) as Partial<MemoryOverview>;
  if (typeof d.store !== "object" || d.store === null || !Array.isArray(d.spaces)) throw new ApiError("not-ready", 200);
  return {
    store: d.store,
    profile: typeof d.profile === "string" ? d.profile : "",
    map: typeof d.map === "string" ? d.map : "",
    spaces: d.spaces.map((s) => ({ ...s, memories: Array.isArray(s.memories) ? s.memories : [], pages: Array.isArray(s.pages) ? s.pages : [] })),
    more: typeof d.more === "number" ? d.more : 0,
  };
}

/** What the person's knowledge store remembers, by space, with the profile and the map. */
export async function memoryOverview(): Promise<MemoryOverview> {
  return overviewFrom(await call("GET", memoryPath));
}

/** Forgets one fact the memory pass added. */
export async function forgetFact(sourceId: string, fact: string): Promise<MemoryChange> {
  return (await call("POST", `${memoryPath}/forget`, { source_id: sourceId, fact })) as MemoryChange;
}

/** Corrects one fact the memory pass added. */
export async function correctFact(sourceId: string, fact: string, text: string): Promise<MemoryChange> {
  return (await call("POST", `${memoryPath}/correct`, { source_id: sourceId, fact, text })) as MemoryChange;
}

/** Says a replaced fact is still so. */
export async function factStillTrue(id: number): Promise<void> {
  await call("POST", `${memoryPath}/still-true`, { id });
}

function pageFrom(data: unknown): MemoryPageView {
  const d = (data ?? {}) as Partial<MemoryPageView>;
  if (typeof d.id !== "string" || typeof d.title !== "string") throw new ApiError("not-ready", 200);
  return { ...(d as MemoryPageView), summary: d.summary ?? "", body: d.body ?? "", sources: d.sources ?? 0, can_change: d.can_change === true };
}

/**
 * Where every page is saved from, as a zip of Markdown files in the shape
 * the import reads (P6-13). It is a link to follow, not a call: the browser
 * saves what it answers.
 */
export const memoryExportURL = `${memoryPath}/export`;

const pagePath = (id: string) => `${memoryPath}/pages/${encodeURIComponent(id)}`;

/** One page of the store, whole. */
export async function readMemoryPage(id: string): Promise<MemoryPageView> {
  return pageFrom(await call("GET", pagePath(id)));
}

/** Writes a new page of the person's own into a group. */
export async function newMemoryPage(space: string, draft: MemoryDraft): Promise<MemoryPageView> {
  return pageFrom(await call("POST", `${memoryPath}/pages`, { space, ...draft }));
}

/** Replaces a page's title, opening line and words. */
export async function changeMemoryPage(id: string, draft: MemoryDraft): Promise<MemoryPageView> {
  return pageFrom(await call("PUT", pagePath(id), draft));
}

/**
 * Marks a group, which is a space of the store, sensitive or normal again.
 * What is in a sensitive group reaches only models marked local or trusted.
 */
export async function labelMemorySpace(name: string, sensitive: boolean): Promise<void> {
  await call("PUT", `${memoryPath}/spaces/${encodeURIComponent(name)}`, { sensitive });
}

/**
 * Changes a page by saying what to change: a model that is local or
 * trusted is shown the page and the words, and writes the page again.
 */
export async function reviseMemoryPage(id: string, ask: string): Promise<MemoryPageView> {
  return pageFrom(await call("POST", `${pagePath(id)}/revise`, { ask }));
}

/** Takes a page out of the store for good. */
export async function removeMemoryPage(id: string): Promise<void> {
  await call("DELETE", pagePath(id));
}

/** Brings in a zip: an open copy of a memory, or Markdown pages such as another assistant's memory export. */
export async function importMemory(file: File): Promise<ImportDone> {
  let res: Response;
  try {
    res = await fetch(`${memoryPath}/import`, {
      method: "POST",
      credentials: "same-origin",
      headers: { Accept: "application/json", "Content-Type": "application/zip" },
      body: file,
    });
  } catch {
    throw new ApiError("not-ready", 0);
  }
  if (!res.ok) throw await errorFrom(res);
  let d: Partial<ImportDone>;
  try {
    d = (await res.json()) as Partial<ImportDone>;
  } catch {
    throw new ApiError("not-ready", res.status);
  }
  return doneFrom(d);
}

function doneFrom(d: Partial<ImportDone>): ImportDone {
  return { ...d, added: d.added ?? 0, changed: d.changed ?? 0, same: d.same ?? 0, spaces: d.spaces ?? [], skipped: d.skipped ?? [] };
}

/**
 * The whole memory as one file (P28-01): sealed under a passphrase, or
 * open for another assistant's tools when there is none.
 */
export async function copyMemory(passphrase: string): Promise<{ name: string; file: Blob }> {
  let res: Response;
  try {
    res = await fetch(`${memoryPath}/copy`, {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(passphrase === "" ? { open: true } : { passphrase }),
    });
  } catch {
    throw new ApiError("not-ready", 0);
  }
  if (!res.ok) throw await errorFrom(res);
  return { name: savedName(res.headers.get("Content-Disposition"), passphrase !== ""), file: await res.blob() };
}

/** Brings in a sealed copy. */
export async function bringInCopy(file: File, passphrase: string): Promise<ImportDone> {
  return doneFrom((await call("POST", `${memoryPath}/copy/in`, { file: base64(new Uint8Array(await file.arrayBuffer())), passphrase })) as Partial<ImportDone>);
}

/** Whether a file is a sealed copy, by how it starts. */
export async function isSealedCopy(file: File): Promise<boolean> {
  return sealedStart(new Uint8Array(await file.slice(0, 4).arrayBuffer()));
}

/** Makes an incognito chat: no memory, no recap, not found by past-chat search, deleted when left. */
export async function createIncognitoChat(): Promise<OpenChat> {
  const d = (await call("POST", "/api/v1/chats/incognito")) as Partial<OpenChat> | undefined;
  if (!d?.chat) throw new ApiError("not-ready", 200);
  return { chat: d.chat, messages: d.messages ?? [], model: d.model ?? { source: "none", models: [] }, turns: d.turns ?? [] };
}

/** Whether a chat is incognito. */
export async function isIncognito(chatId: string): Promise<boolean> {
  const d = (await call("GET", `${chatPath(chatId)}/memory`)) as { incognito?: unknown } | undefined;
  return d?.incognito === true;
}

/** Tells the server the person left an incognito chat, so it is deleted. */
export async function closeIncognito(chatId: string): Promise<void> {
  await call("POST", `${chatPath(chatId)}/close`);
}

/** The same, for a page that is going away: the browser sends it after the page has gone. */
export function closeIncognitoAsPageGoes(chatId: string): boolean {
  return typeof navigator.sendBeacon === "function" && navigator.sendBeacon(`${chatPath(chatId)}/close`);
}
