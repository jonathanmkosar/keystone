// The admin account's calls for views (P15-04): the install's view sets,
// and one person's views as the admin gave them. A person's set, additions
// and removals are changed with changePersonSetting (adminSettingsCalls.ts).
// docs/architecture/views.md has the design and docs/api/openapi.json every
// shape.

import { ApiError, call } from "./api";

const admin = "/api/v1/admin";

/** One view: what it is, and what a person without it does not get. */
export type ViewInfo = { id: string; label: string; parent?: string; screens: string[]; routes: string[]; tools: string[]; always: boolean; note: string };

export type ViewSet = {
  name: string;
  views: string[];
  /** Keystone ships a set of this name: it cannot be removed. */
  shipped: boolean;
  /** It cannot be changed either: full. */
  fixed: boolean;
  /** A shipped set the admin changed: it can be put back. */
  changed?: boolean;
};

export type ViewSets = { views: ViewInfo[]; sets: ViewSet[] };

export type PersonView = { id: string; label: string; parent?: string; always: boolean; in_set: boolean; on: boolean };

export type PersonViews = { person: string; set: string; set_missing: boolean; add: string[]; remove: string[]; sets: string[]; views: PersonView[] };

function setsFrom(data: unknown): ViewSets {
  const d = data as Partial<ViewSets> | undefined;
  if (!d || !Array.isArray(d.views) || !Array.isArray(d.sets)) throw new ApiError("not-ready", 200);
  return { views: d.views, sets: d.sets };
}

/** The view list and every set. */
export async function listViewSets(): Promise<ViewSets> {
  return setsFrom(await call("GET", `${admin}/view-sets`));
}

/** Makes or changes a set. */
export async function putViewSet(name: string, views: string[]): Promise<ViewSets> {
  return setsFrom(await call("PUT", `${admin}/view-sets`, { name, views }));
}

/** Removes one of the admin's own sets, or puts simple back as shipped. */
export async function removeViewSet(name: string): Promise<ViewSets> {
  return setsFrom(await call("PUT", `${admin}/view-sets`, { name, remove: true }));
}

/** One person's views as the admin gave them. Their log records the read. */
export async function readPersonViews(id: string): Promise<PersonViews> {
  const d = (await call("GET", `${admin}/people/${encodeURIComponent(id)}/views`)) as Partial<PersonViews> | undefined;
  if (!d || !Array.isArray(d.views) || !Array.isArray(d.sets) || typeof d.set !== "string") throw new ApiError("not-ready", 200);
  return d as PersonViews;
}
