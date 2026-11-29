// Archiving chats and pinning projects (P10-13). The side menu (P10-14) and
// the chat's menu (P10-15) use these calls; the file is the same in all
// three items. docs/plan/SPEC-menus-and-settings.md has the contract.

import { call, type Chat } from "./api";

/** True for an archived chat. A server before P10-13 never says so. */
export function isArchived(chat: Chat): boolean {
  return (chat as Chat & { archived?: unknown }).archived === true;
}

/** True for a project pinned to the side menu. */
export function isPinnedProject(project: object): boolean {
  return (project as { pinned?: unknown }).pinned === true;
}

/** Archives a chat, or brings it back. It throws when the server refuses. */
export async function archiveChat(id: string, archived: boolean): Promise<Chat> {
  return (await call("PATCH", `/api/v1/chats/${encodeURIComponent(id)}`, { archived })) as Chat;
}

/** Pins a project to the side menu, or takes it off. */
export async function pinProject(id: string, pinned: boolean): Promise<void> {
  await call("PATCH", `/api/v1/projects/${encodeURIComponent(id)}`, { pinned });
}

/** The archived chats, the one active last first. */
export async function listArchivedChats(): Promise<{ chats: Chat[]; more: boolean }> {
  const data = (await call("GET", "/api/v1/chats?archived=only")) as { chats?: Chat[]; more?: boolean } | undefined;
  return { chats: Array.isArray(data?.chats) ? data.chats : [], more: data?.more === true };
}
