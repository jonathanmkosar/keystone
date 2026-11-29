// The admin's connectors (P7-10): what a person sees of those they get, on
// GET /api/v1/connectors, and the admin's routes under
// /api/v1/admin/default-connectors. docs/architecture/connectors.md, "The
// admin's connectors", has the design and docs/api/openapi.json every
// shape. No call here sends a token anywhere but in the body that stores
// it, and no answer holds one.

import { ApiError, call } from "./api";
import { connectorStateWords, type ConnectorState } from "./sharedConnectorWords";

export type SharedTool = { name: string; tool: string; title?: string; description: string; read_only: boolean };

/** One of the admin's connectors as a person sees it: by name and state. */
export type SharedRow = {
  name: string;
  label: string;
  for: "everyone" | "you";
  enabled: boolean;
  state: ConnectorState;
  why?: string;
  back?: string;
  calls: number;
  outside: boolean;
  tools: SharedTool[];
};

/** A person's own connector, as far as the Operations rows read it. */
export type OwnRow = { name: string; label: string; enabled: boolean; listed?: string; problem?: string; tools: unknown[] };

export type ConnectorsView = { own: OwnRow[]; shared: SharedRow[] };

function check<T>(data: unknown, ok: (d: T) => boolean): T {
  const d = data as T;
  if (!d || !ok(d)) throw new ApiError("not-ready", 200);
  return d;
}

/** The person's own connectors and the admin's they get. */
export async function readConnectorsView(): Promise<ConnectorsView> {
  const d = check<{ connectors: OwnRow[]; shared?: SharedRow[] }>(await call("GET", "/api/v1/connectors"), (x) => Array.isArray(x.connectors));
  return { own: d.connectors, shared: d.shared ?? [] };
}

export type Limits = { per_minute: number; per_hour: number; per_day: number; per_month: number };

/** One of the admin's connectors as the admin sees it. */
export type AdminConnector = {
  name: string;
  label: string;
  transport: string;
  command?: string;
  args: string[];
  env_names: string[];
  token_env?: string;
  url?: string;
  local: boolean;
  for: string;
  for_name?: string;
  limits: Limits;
  enabled: boolean;
  outside: boolean;
  has_token: boolean;
  added_by: string;
  created: string;
  updated: string;
  listed?: string;
  problem?: string;
  tools: { tool: string; title?: string; description: string; read_only: boolean }[];
  state: ConnectorState;
  why?: string;
  back?: string;
  minute: number;
  hour: number;
  day: number;
  month: number;
  caps: Limits;
  use: { person: string; name: string; calls: number }[];
};

export type AddBody = {
  name: string;
  label: string;
  url: string;
  local: boolean;
  for: string;
  limits: Limits;
  enabled: boolean;
  outside: boolean;
  token?: string;
};

export type Change = Partial<{ label: string; url: string; local: boolean; for: string; limits: Limits; enabled: boolean; outside: boolean; token: string; clear_token: boolean }>;

const admin = "/api/v1/admin/default-connectors";

/** Every one of the admin's connectors, with where each stands. */
export async function listAdminConnectors(): Promise<AdminConnector[]> {
  return check<{ connectors: AdminConnector[] }>(await call("GET", admin), (d) => Array.isArray(d.connectors)).connectors;
}

/** Adds a remote connector, with its token, and reaches it. */
export async function addAdminConnector(body: AddBody): Promise<AdminConnector> {
  return check<{ connector: AdminConnector }>(await call("POST", admin, body), (d) => !!d.connector).connector;
}

/** Changes one; a token given is stored in place of the one there. */
export async function changeAdminConnector(name: string, change: Change): Promise<AdminConnector> {
  return check<{ connector: AdminConnector }>(await call("PUT", `${admin}/${encodeURIComponent(name)}`, change), (d) => !!d.connector).connector;
}

/** Removes one, its token and its counts. */
export async function removeAdminConnector(name: string): Promise<void> {
  await call("DELETE", `${admin}/${encodeURIComponent(name)}`);
}

/** Reaches one now and keeps what it lists. */
export async function checkAdminConnector(name: string): Promise<AdminConnector> {
  return check<{ connector: AdminConnector }>(await call("POST", `${admin}/${encodeURIComponent(name)}/check`), (d) => !!d.connector).connector;
}

export { connectorStateWords };
