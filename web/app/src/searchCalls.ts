// Web search providers (P7-08): a person's own and the admin's they get, on
// /api/v1/web-search, and the admin's under /api/v1/admin/web-search.
// docs/architecture/web-search.md, "The screens", has the design and
// docs/api/openapi.json every shape. No call here sends a key anywhere but
// in the body that stores it, and no answer holds one.

import { ApiError, call } from "./api";

export type SearchState = "ready" | "cooling" | "out" | "failing" | "refused";

export type SearchKind = { name: string; title: string; takes_key: boolean; needs_endpoint: boolean };

/** Where a provider stands, as both screens read it. */
export type Standing = {
  state: SearchState;
  why?: string;
  until?: string;
  test_due?: string;
  left?: number;
  left_from?: "provider" | "count";
  searches: number;
};

/** One of a person's own providers. */
export type OwnProvider = Standing & {
  name: string;
  kind: string;
  kind_title: string;
  endpoint?: string;
  monthly_quota: number;
  free_quota: number;
  resets?: string;
  cost_per_search: number;
  enabled: boolean;
  takes_key: boolean;
  key_set: boolean;
  cost_micros: number;
};

/** One of the admin's providers as a person is shown it: by name only. */
export type Offer = { name: string; group: "person" | "general"; state: SearchState; until?: string; test_due?: string; left?: number; searches: number };

export type SearchView = { own: OwnProvider[]; offered: Offer[]; offered_problem?: string; kinds: SearchKind[] };

/** The fields a screen sets on a provider. */
export type Entry = {
  name: string;
  kind: string;
  endpoint?: string;
  monthly_quota?: number;
  free_quota?: number;
  resets?: string;
  cost_per_search?: number;
  enabled?: boolean;
};

export type EntryChange = Partial<Omit<Entry, "name" | "kind">> & { key?: string };

function check<T>(data: unknown, ok: (d: T) => boolean): T {
  const d = data as T;
  if (!d || !ok(d)) throw new ApiError("not-ready", 200);
  return d;
}

const mine = "/api/v1/web-search";

function isView(d: SearchView): boolean {
  return Array.isArray(d.own) && Array.isArray(d.offered) && Array.isArray(d.kinds);
}

/** The person's own providers, the admin's they get, and the kinds. */
export async function readSearch(): Promise<SearchView> {
  return check<SearchView>(await call("GET", mine), isView);
}

/** Adds one of the person's own, with its key. */
export async function addOwn(entry: Entry, key: string): Promise<OwnProvider> {
  return check<{ provider: OwnProvider }>(await call("POST", `${mine}/providers`, { ...entry, key: key || undefined }), (d) => !!d.provider).provider;
}

/** Changes one of the person's own; a key given is stored in place of the one there. */
export async function changeOwn(name: string, change: EntryChange): Promise<OwnProvider> {
  return check<{ provider: OwnProvider }>(await call("PUT", `${mine}/providers/${encodeURIComponent(name)}`, change), (d) => !!d.provider).provider;
}

/** Removes one of the person's own, with its key. */
export async function removeOwn(name: string): Promise<void> {
  await call("DELETE", `${mine}/providers/${encodeURIComponent(name)}`);
}

/** Orders the person's own. */
export async function orderOwn(order: string[]): Promise<SearchView> {
  return check<SearchView>(await call("PUT", `${mine}/providers`, { order }), isView);
}

/** One of the admin's providers as the admin sees it. */
export type AdminProvider = Standing & {
  name: string;
  kind: string;
  kind_title: string;
  endpoint?: string;
  monthly_quota: number;
  free_quota: number;
  resets?: string;
  cost_per_search: number;
  enabled: boolean;
  trusted: boolean;
  for: string;
  for_name?: string;
  gone?: boolean;
  takes_key: boolean;
  key_set: boolean;
  cost_micros: number;
  use: { person: string; name?: string; searches: number; cost_micros: number }[];
};

export type AdminList = { providers: AdminProvider[]; kinds: SearchKind[]; people: { id: string; name: string }[] };

export type AdminEntry = Entry & { trusted?: boolean; for: string };

export type AdminChange = EntryChange & { trusted?: boolean; for?: string };

/** One person's web search this month: their own only as counts. */
export type PersonUse = {
  person: string;
  name: string;
  own_providers: number;
  own: { searches: number; cost_micros: number };
  admin: { provider: string; searches: number; cost_micros: number }[];
  problem?: string;
};

const admin = "/api/v1/admin/web-search";

function isAdminList(d: AdminList): boolean {
  return Array.isArray(d.providers) && Array.isArray(d.kinds);
}

/** Every one of the admin's providers, with where each stands. */
export async function listAdminSearch(): Promise<AdminList> {
  return check<AdminList>(await call("GET", admin), isAdminList);
}

/** Adds one of the admin's, for everyone or one person, with its key. */
export async function addAdminSearch(entry: AdminEntry, key: string): Promise<AdminProvider> {
  return check<{ provider: AdminProvider }>(await call("POST", admin, { ...entry, key: key || undefined }), (d) => !!d.provider).provider;
}

/** Changes one of the admin's; a key given is stored in place of the one there. */
export async function changeAdminSearch(name: string, change: AdminChange): Promise<AdminProvider> {
  return check<{ provider: AdminProvider }>(await call("PUT", `${admin}/${encodeURIComponent(name)}`, change), (d) => !!d.provider).provider;
}

/** Removes one of the admin's, with its key. */
export async function removeAdminSearch(name: string): Promise<void> {
  await call("DELETE", `${admin}/${encodeURIComponent(name)}`);
}

/** Orders the admin's named; the rest stay where they are. */
export async function orderAdminSearch(order: string[]): Promise<AdminList> {
  return check<AdminList>(await call("PUT", admin, { order }), isAdminList);
}

/** Each person's web search this month. Each person's log records the read. */
export async function readSearchUse(): Promise<PersonUse[]> {
  return check<{ people: PersonUse[] }>(await call("GET", `${admin}/use`), (d) => Array.isArray(d.people)).people;
}
