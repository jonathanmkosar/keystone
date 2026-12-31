// The calls of Settings, Password and devices (P2-07). The routes are in
// docs/architecture/signin.md, and their shapes in docs/api/openapi.json.

import { ApiError, call } from "./api";

/** One place the person is signed in. */
export type DeviceSession = {
  id: string;
  /** What it is, such as Safari on iPhone. Absent when it is not known. */
  device?: string;
  method: string;
  created: string;
  /** When it was last used, to a few minutes. */
  seen?: string;
  expires: string;
  /** This browser. */
  current: boolean;
};

export type Account = { sessions: DeviceSession[]; has_password: boolean; password_min_length: number };

const sessions = "/api/v1/me/sessions";

function count(data: unknown): number {
  const n = (data as { ended?: unknown } | undefined)?.ended;
  if (typeof n !== "number") throw new ApiError("not-ready", 200);
  return n;
}

export async function readAccount(): Promise<Account> {
  const data = (await call("GET", sessions)) as Account | undefined;
  if (!Array.isArray(data?.sessions) || typeof data.has_password !== "boolean") throw new ApiError("not-ready", 200);
  return data;
}

/** Signs one device out. */
export async function endSession(id: string): Promise<void> {
  await call("DELETE", `${sessions}/${encodeURIComponent(id)}`);
}

/** Signs every device out but this one, and says how many. */
export async function endOtherSessions(): Promise<number> {
  return count(await call("DELETE", sessions));
}

/** Changes the password. Every other device is signed out: how many. */
export async function changePassword(current: string, next: string): Promise<number> {
  return count(await call("PUT", "/api/v1/me/password", { current, new: next }));
}
