// The chat's menu (P10-15): which rows it has for a chat in a given state,
// and their words. A plain function with no browser and no React, so the
// tests can run it; ChatMenu.tsx draws the rows, the same on desktop and on
// a phone. docs/plan/SPEC-menus-and-settings.md, section 4.

import type { IconName } from "./Icon";

export type ChatMenuState = {
  /** An incognito chat keeps no record and is deleted when left: nothing that keeps it is offered. */
  incognito: boolean;
  /** The chat is archived (P10-13): the row brings it back. */
  archived: boolean;
  /** The chat is pinned; the API calls it starred. */
  pinned: boolean;
  /** The chat is in a project: the project's row says Move. */
  inProject: boolean;
  /** A turn is running: a handoff waits for it. */
  busy: boolean;
};

export type ChatMenuId = "new" | "pin" | "find" | "outline" | "share" | "rename" | "handoff" | "project" | "archive" | "debug" | "delete";

export type ChatMenuItem = {
  id: ChatMenuId;
  label: string;
  icon: IconName;
  /** Drawn in the error colour; Delete asks before it acts. */
  danger?: boolean;
  disabled?: boolean;
  /** The row's tooltip, when its label needs a word more. */
  title?: string;
};

/** The menu's rows for a chat, in the spec's order. */
export function chatMenuItems(s: ChatMenuState): ChatMenuItem[] {
  const keeps = !s.incognito;
  const rows: (ChatMenuItem | false)[] = [
    { id: "new", label: "New chat", icon: "newchat" },
    keeps && { id: "pin", label: s.pinned ? "Unpin" : "Pin", icon: "pin", title: s.pinned ? "Take this chat out of Pinned" : "Keep this chat in Pinned, at the top of the side menu" },
    { id: "find", label: "Find in chat", icon: "search" },
    { id: "outline", label: "Conversation outline", icon: "outline" },
    keeps && { id: "share", label: "Share", icon: "link" },
    { id: "rename", label: "Rename", icon: "pencil" },
    keeps && {
      id: "handoff",
      label: "Hand off",
      icon: "handoff",
      disabled: s.busy,
      title: s.busy ? "Wait for the reply to finish, then hand off" : "Open a fresh chat that carries a summary of this one, linked back to it",
    },
    keeps && { id: "project", label: s.inProject ? "Move" : "Add to project", icon: "projects" },
    keeps && { id: "archive", label: s.archived ? "Unarchive" : "Archive", icon: "archive", title: s.archived ? "Bring this chat back to Recents" : "Take this chat out of Recents; a new message brings it back" },
    // An incognito chat keeps no record, so it has no file of one either (decision 1024).
    keeps && { id: "debug", label: "Debug file", icon: "download", title: "Save a file with everything Keystone holds about this chat, to find out why something went wrong" },
    { id: "delete", label: "Delete", icon: "trash", danger: true },
  ];
  return rows.filter((r): r is ChatMenuItem => r !== false);
}

/** The question Delete asks before it acts. */
export const deleteQuestion = "Delete this chat, with its messages and its files? It cannot be brought back.";

/** What Debug file says before it saves: what the file holds, so it is given only to someone trusted. */
export const debugFileQuestion =
  "Save this chat's debug file? It holds everything in the chat: every message, what tools read for it, such as mail and web pages, and what each model was sent and answered. Keys and tokens are taken out. Give it only to someone you trust to help.";

/** Where a chat's debug file is served, as a file to save (GET /chats/{id}/debug). */
export function debugFileURL(chatId: string): string {
  return `/api/v1/chats/${encodeURIComponent(chatId)}/debug`;
}
