// What the chat's menu has open (P10-15): the menu itself and where it was
// opened from, the title's rename box, the find bar and the outline. Held
// outside the screens, as attached.ts holds a chat's links, because the
// header (Shell.tsx, ChatTitle.tsx, ChatMenu.tsx) opens them and the chat's
// screen (Chat.tsx) draws the bar and the outline. Each chat starts with
// everything closed; opening another chat closes what the last one had.

import { useSyncExternalStore } from "react";

export type ChatTools = {
  chatId: string;
  /** The menu, and what opened it: the title, or the … button. */
  menu: "" | "title" | "more";
  rename: boolean;
  find: boolean;
  /** Counts each request to put the focus in the find box, so a second Ctrl+F refocuses it. */
  findFocus: number;
  outline: boolean;
};

const closed = (chatId: string): ChatTools => ({ chatId, menu: "", rename: false, find: false, findFocus: 0, outline: false });

let now: ChatTools = closed("");
const listeners = new Set<() => void>();

function subscribe(fn: () => void): () => void {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

/** Changes what is open for a chat. Another chat's request starts from everything closed. */
export function setChatTools(chatId: string, change: Partial<Omit<ChatTools, "chatId">>) {
  const from = now.chatId === chatId ? now : closed(chatId);
  now = { ...from, ...change };
  listeners.forEach((fn) => fn());
}

/** What is open for this chat. */
export function useChatTools(chatId: string): ChatTools {
  const value = useSyncExternalStore(subscribe, () => now);
  return value.chatId === chatId ? value : closed(chatId);
}

/** What is open now, for whichever chat asked last. */
export function openNow(): ChatTools {
  return now;
}

/**
 * A chat's screen goes away on a phone: its sheets go with it. Swiping back
 * with the outline up left it open, and it covered the chat the next time
 * the chat was opened (P10-05). Another chat's sheets are not touched.
 */
export function leaveSheets(chatId: string) {
  if (now.chatId === chatId && (now.menu !== "" || now.outline)) setChatTools(chatId, { menu: "", outline: false });
}

/** Opens the find bar and puts the focus in its box. */
export function openFind(chatId: string) {
  const from = now.chatId === chatId ? now.findFocus : 0;
  setChatTools(chatId, { menu: "", find: true, findFocus: from + 1 });
}

/** Scrolls the conversation to a message and lights it for a moment. */
export function showItem(key: string) {
  const el = document.querySelector<HTMLElement>(`[data-item="${CSS.escape(key)}"]`);
  if (!el) return;
  const still = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  el.scrollIntoView({ block: "start", behavior: still ? "auto" : "smooth" });
  el.classList.remove("is-lit");
  void el.offsetWidth; // so lighting it again starts the fade again
  el.classList.add("is-lit");
  window.setTimeout(() => el.classList.remove("is-lit"), 2200);
}
