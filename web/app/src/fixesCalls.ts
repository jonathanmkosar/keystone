// The calls of what went wrong and its fixes (P27-01). The routes are in
// docs/architecture/fixes.md, and their shapes in docs/api/openapi.json.

import { ApiError, call } from "./api";
import type { Fixes, FixThing } from "./fixesWords";

const path = "/api/v1/fixes";
const one = (id: string) => `${path}/${encodeURIComponent(id)}`;

function list(data: unknown): Fixes {
  const got = data as Partial<Fixes> | undefined;
  if (!Array.isArray(got?.things) || !Array.isArray(got.cases)) throw new ApiError("not-ready", 200);
  return got as Fixes;
}

export const listFixes = async (): Promise<Fixes> => list(await call("GET", path));
export const runCases = async (): Promise<Fixes> => list(await call("POST", "/api/v1/fix-cases/run"));

export async function answerFix(id: string, how: "apply" | "decline" | "look"): Promise<void> {
  await call("POST", `${one(id)}/${how}`);
}

export async function removeFix(id: string): Promise<void> {
  await call("DELETE", one(id));
}

/** Says a reply was not right, and what it should have been. */
export async function notRight(chatId: string, turnId: string, note: string): Promise<FixThing> {
  return (await call("POST", `/api/v1/chats/${encodeURIComponent(chatId)}/turns/${encodeURIComponent(turnId)}/wrong`, { note })) as FixThing;
}
