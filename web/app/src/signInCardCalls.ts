// Signing in from the chat (P10-10): the routes the cards and Signed-in
// sites call. docs/architecture/browser-use.md has the server's side.

import { ApiError, call } from "./api";
import type { SignInAnswer, SignInRequest } from "./signInCardWords";
import type { Site } from "./signInWords";

const turnPath = (r: SignInRequest) => `/api/v1/chats/${encodeURIComponent(r.chat_id)}/turns/${encodeURIComponent(r.turn_id)}`;

function object(v: unknown): Record<string, unknown> {
  if (typeof v !== "object" || v === null) throw new ApiError("not-ready", 200);
  return v as Record<string, unknown>;
}

/** Answers a card. A password or a code goes to Keystone's own route only, and nowhere else. */
export async function answerCard(r: SignInRequest, body: SignInAnswer): Promise<void> {
  await call("POST", `${turnPath(r)}/signin`, body);
}

/** The user name a refused sign-in card is filled with, while it waits. */
export async function refusedUsername(r: SignInRequest): Promise<string> {
  const d = object(await call("GET", `${turnPath(r)}/signin/${encodeURIComponent(r.id)}`));
  return typeof d.username === "string" ? d.username : "";
}

const sites = "/api/v1/browser/sites";

/** Change password: saves a site's user name and password in the person's vault. */
export async function savePassword(id: string, username: string, password: string): Promise<Site> {
  return object(await call("PUT", `${sites}/${encodeURIComponent(id)}/password`, { username, password })) as Site;
}

/** Remove password. */
export async function removePassword(id: string): Promise<Site> {
  return object(await call("DELETE", `${sites}/${encodeURIComponent(id)}/password`)) as Site;
}

/** Sign in by itself (self) or Ask first (ask). */
export async function setSignInHow(id: string, signin: "self" | "ask"): Promise<Site> {
  return object(await call("PUT", `${sites}/${encodeURIComponent(id)}/signin`, { signin })) as Site;
}
