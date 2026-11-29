// The routes of signed-in sites and the sign-in view (P10-09), as the
// screens call them. docs/architecture/browser-use.md has the server's side.

import { ApiError, call } from "./api";
import type { Closed, Frame, InputEvent, Site, SitesReply } from "./signInWords";

const base = "/api/v1/browser";

function object(v: unknown): Record<string, unknown> {
  if (typeof v !== "object" || v === null) throw new ApiError("not-ready", 200);
  return v as Record<string, unknown>;
}

export async function listSites(): Promise<SitesReply> {
  const d = object(await call("GET", `${base}/sites`));
  if (!Array.isArray(d.sites)) throw new ApiError("not-ready", 200);
  return { sites: d.sites as Site[], browser_use: d.browser_use === true, signing: typeof d.signing === "string" ? d.signing : undefined };
}

export async function addSite(domain: string): Promise<Site> {
  return object(await call("POST", `${base}/sites`, { domain })) as Site;
}

export async function setSensitive(id: string, sensitive: boolean): Promise<Site> {
  return object(await call("PATCH", `${base}/sites/${encodeURIComponent(id)}`, { sensitive })) as Site;
}

export async function forgetSite(id: string): Promise<void> {
  await call("DELETE", `${base}/sites/${encodeURIComponent(id)}`);
}

export async function openSignIn(site: string): Promise<Site> {
  return object(await call("POST", `${base}/signin`, { site })) as Site;
}

/** One poll: the waiting events go to the page, and a screenshot comes back. */
export async function pollSignIn(events: InputEvent[]): Promise<Frame> {
  return object(await call("POST", `${base}/signin/frame`, { events })) as Frame;
}

export async function finishSignIn(keep: boolean): Promise<Closed> {
  return object(await call("POST", `${base}/signin/${keep ? "done" : "cancel"}`)) as Closed;
}
