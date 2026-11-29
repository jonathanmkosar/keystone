// Signed-in sites and the sign-in view (P10-09): the pure part. The shapes
// the routes answer with, every word the Signed-in sites rows and the view
// show, and how a person's click, wheel and key on the screenshot become
// the events the server hands to the agent's browser. It imports nothing,
// so Node's own test runner runs it as it is (test/signInWords.test.ts,
// decision 0501).
//
// What the person types in the view is held here only as events waiting
// for the next poll, and never written anywhere: not to the console, not to
// storage, not to the page.

/** One of the person's signed-in sites, as GET /api/v1/browser/sites gives it. */
export type Site = {
  id: string;
  domain: string;
  sensitive: boolean;
  added: string;
  /** When last signed in through the view; empty is never. */
  signed_in: string;
  /** When the agent last used it; empty is never. */
  used: string;
  /** P10-10: a password is saved for it (never the value), and whether the agent signs in by itself (self) or asks first (ask). */
  password?: boolean;
  signin?: string;
};

export type SitesReply = { sites: Site[]; browser_use: boolean; signing?: string };

/** One poll's answer: the screenshot and where the page is. */
export type Frame = {
  open: boolean;
  closed?: string;
  site?: string;
  url?: string;
  title?: string;
  /** The number of the poll's screenshot, a JPEG read from shotPath. */
  shot?: number;
  width?: number;
  height?: number;
  idle_ms?: number;
};

/** What closing the view kept: cookie names by site, never a value. */
export type Closed = { site: string; how: string; kept: Record<string, string[]> };

/** One of the person's own clicks, scrolls or keys, as the server takes it. */
export type InputEvent = {
  type: "click" | "wheel" | "key";
  x?: number;
  y?: number;
  dx?: number;
  dy?: number;
  key?: string;
  code?: string;
  shift?: boolean;
  ctrl?: boolean;
  alt?: boolean;
  meta?: boolean;
};

/** The keys with a name the server sends to the page; any one character is sent too. */
export const namedKeys = ["Enter", "Backspace", "Tab", "Escape", "Delete", "ArrowLeft", "ArrowUp", "ArrowRight", "ArrowDown", "Home", "End", "PageUp", "PageDown"];

/**
 * Where a poll's screenshot is read: a route of Keystone's own, since the
 * page takes images from its own address only. "" for a frame with none.
 */
export function shotPath(shot: number | undefined): string {
  return shot && shot > 0 ? `/api/v1/browser/signin/shots/${Math.floor(shot)}` : "";
}

/** How often the view polls, in milliseconds: about twice a second. */
export const pollMs = 500;

/** The most events one poll carries; the server refuses more. */
export const maxEvents = 256;

/** A keydown as the view reads it from the page. */
export type KeyLike = { key: string; code?: string; shiftKey?: boolean; ctrlKey?: boolean; altKey?: boolean; metaKey?: boolean; isComposing?: boolean };

/**
 * The event a keydown sends, or null for one it does not: a modifier alone
 * (Shift, Control), a key of no name the page reads, or one in the middle of
 * composing a character.
 */
export function keyEvent(e: KeyLike): InputEvent | null {
  if (e.isComposing) return null;
  const named = namedKeys.includes(e.key);
  if (!named && [...e.key].length !== 1) return null;
  const ev: InputEvent = { type: "key", key: e.key, code: (e.code ?? "").slice(0, 32) };
  if (e.shiftKey) ev.shift = true;
  if (e.ctrlKey) ev.ctrl = true;
  if (e.altKey) ev.alt = true;
  if (e.metaKey) ev.meta = true;
  return ev;
}

/**
 * The events for text the typing box took (a phone's keyboard gives its
 * characters this way, not as keydowns): one key a character, in order. A
 * line break is Enter and a tab is Tab; any other control character is
 * dropped.
 */
export function textEvents(text: string): InputEvent[] {
  const out: InputEvent[] = [];
  for (const ch of text) {
    if (ch === "\n" || ch === "\r") out.push({ type: "key", key: "Enter", code: "Enter" });
    else if (ch === "\t") out.push({ type: "key", key: "Tab", code: "Tab" });
    else if (ch >= " " && ch !== "\u007f") out.push({ type: "key", key: ch, code: "" });
  }
  return out;
}

/** A box on the screen: where the screenshot is drawn. */
export type Box = { left: number; top: number; width: number; height: number };

/**
 * Where a point on the drawn screenshot is in the browser's own pixels,
 * which the screenshot is drawn from at whatever size fits: null outside it.
 */
export function pointAt(clientX: number, clientY: number, box: Box, width: number, height: number): { x: number; y: number } | null {
  if (box.width <= 0 || box.height <= 0 || width <= 0 || height <= 0) return null;
  const fx = (clientX - box.left) / box.width;
  const fy = (clientY - box.top) / box.height;
  if (fx < 0 || fy < 0 || fx > 1 || fy > 1) return null;
  return { x: Math.round(fx * width), y: Math.round(fy * height) };
}

/** A click on the drawn screenshot, or null outside it. */
export function clickEvent(clientX: number, clientY: number, box: Box, width: number, height: number): InputEvent | null {
  const at = pointAt(clientX, clientY, box, width, height);
  return at ? { type: "click", x: at.x, y: at.y } : null;
}

/** A wheel on the drawn screenshot, scaled to the browser's pixels, or null outside it. */
export function wheelEvent(clientX: number, clientY: number, dx: number, dy: number, box: Box, width: number, height: number): InputEvent | null {
  const at = pointAt(clientX, clientY, box, width, height);
  if (!at) return null;
  const s = box.width > 0 ? width / box.width : 1;
  const clamp = (v: number) => Math.max(-10000, Math.min(10000, Math.round(v * s)));
  return { type: "wheel", x: at.x, y: at.y, dx: clamp(dx), dy: clamp(dy) };
}

/** Takes the waiting events for one poll, at most maxEvents, leaving the rest. */
export function takeBatch(queue: InputEvent[]): InputEvent[] {
  return queue.splice(0, maxEvents);
}

/** How long ago, in round words, from an ISO time, or "" for none. */
export function agoWords(iso: string, now: Date): string {
  if (!iso) return "";
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return "";
  const s = Math.max(0, Math.round((now.getTime() - t) / 1000));
  if (s < 60) return "just now";
  const m = Math.round(s / 60);
  if (m < 60) return m === 1 ? "a minute ago" : `${m} minutes ago`;
  const h = Math.round(m / 60);
  if (h < 48) return h === 1 ? "an hour ago" : `${h} hours ago`;
  const d = Math.round(h / 24);
  return `${d} days ago`;
}

/** The short line under a site's name. */
export function siteLine(site: Site, now: Date): string {
  if (!site.signed_in && site.password) return "Not signed in yet. The agent signs in from the chat with your saved password."; // P10-10
  if (!site.signed_in) return "Not signed in yet. Sign in to let the agent use it as you.";
  const used = site.used ? `Last used ${agoWords(site.used, now)}` : "Not used by the agent yet";
  return `${used}. Signed in ${agoWords(site.signed_in, now)}.`;
}

/** Words of the screen. */
export const words = {
  title: "Signed-in sites",
  about:
    "Sites the agent's browser keeps your sign-in for. The agent asks for a site's password with a card in the chat; with Remember on, Keystone keeps it sealed in your vault and types it only on that site, never showing it to the agent. Every click and every typing on these sites asks you first.",
  off: "Switch browser use on to list a site.",
  none: "No site yet.",
  add: "Add a site",
  addLabel: "The site's main domain, such as example.com",
  signIn: "Sign in",
  signInAgain: "Sign in again",
  sensitive: "Sensitive",
  sensitiveLine: "A chat that reads it goes only to local or trusted models.",
  forget: "Forget",
  forgetAsk: (domain: string) => `Forget ${domain}? Its kept sign-in and any saved password are removed. To sign out at the site itself, sign out there.`,
  viewTitle: (domain: string) => `Sign in to ${domain}`,
  viewNote: "This is the agent's browser. Tap or click a field on the page, then type in the box below it. The agent is not watching, and nothing you type is kept.",
  typeLabel: "Type here",
  typeHint: "Each key goes straight to the page; nothing stays in this box.",
  tab: "Tab",
  enter: "Enter",
  backspace: "Delete a character",
  done: "Done",
  cancel: "Cancel",
  closedIdle: "The view closed after a while with nothing done. Nothing was kept.",
  closedOther: "The view is closed.",
  waiting: "Starting the agent's browser…",
};

/** What Done says it kept. */
export function keptWords(c: Closed): string {
  const n = c.kept[c.site]?.length ?? 0;
  if (n === 0) return `Nothing of ${c.site} was kept: the site set no sign-in. Sign in again to try once more.`;
  return `Signed in to ${c.site}. The agent's browser keeps ${n === 1 ? "one cookie" : `${n} cookies`} for it, sealed in your folder.`;
}

/** How long until the view closes by itself, in words, or "" when far off. */
export function idleWords(ms: number | undefined): string {
  if (ms === undefined || ms > 120_000) return "";
  if (ms <= 0) return "Closing now.";
  const s = Math.ceil(ms / 1000);
  return s > 60 ? `Closes in ${Math.ceil(s / 60)} minutes with nothing done.` : `Closes in ${s} seconds with nothing done.`;
}
