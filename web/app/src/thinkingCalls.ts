// The calls of the Thinking control (P10-17). The routes are in
// docs/architecture/turns.md, "Thinking levels", and their shapes in
// docs/api/openapi.json. Kept apart from api.ts so the two can change
// without touching each other.

import { ApiError, call } from "./api";

export type ChatThinking = {
  chat_id: string;
  /** auto, off, low, medium, high, xhigh or max. */
  thinking: string;
  /** Every value thinking may be set to, auto first. */
  choices: string[];
};

const thinkingPath = (chatId: string) => `/api/v1/chats/${encodeURIComponent(chatId)}/thinking`;

function thinkingFrom(data: unknown): ChatThinking {
  const d = (data ?? {}) as Partial<ChatThinking>;
  if (typeof d.chat_id !== "string" || typeof d.thinking !== "string") throw new ApiError("not-ready", 200);
  return { chat_id: d.chat_id, thinking: d.thinking, choices: Array.isArray(d.choices) ? d.choices : [] };
}

/** How hard the chat's model is asked to think. */
export async function chatThinking(chatId: string): Promise<ChatThinking> {
  return thinkingFrom(await call("GET", thinkingPath(chatId)));
}

/** Sets how hard the chat's model is asked to think, from its next call. */
export async function chooseChatThinking(chatId: string, thinking: string): Promise<ChatThinking> {
  return thinkingFrom(await call("PUT", thinkingPath(chatId), { thinking }));
}
