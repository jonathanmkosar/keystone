// The calls of the Money page (P30). The routes are in
// docs/architecture/money.md, and their shapes in docs/api/openapi.json.
// Every amount is whole cents.

import { ApiError, call, errorFrom } from "./api";

export type AccountKind = "bank" | "card" | "wallet" | "savings" | "loan" | "investment";

export type Account = {
  id: string;
  connection_id?: string;
  org?: string;
  name: string;
  kind: AccountKind;
  currency: string;
  balance_cents?: number;
  available_cents?: number;
  balance_at?: string;
  /** The day of the month its payment is due, as the person typed it. */
  due_day?: number;
  /** Whether it is in the totals. */
  counted: boolean;
  /** The next day its payment is due, YYYY-MM-DD. */
  due?: string;
  /** The day of its newest transaction. */
  through?: string;
  stale?: boolean;
};

export type Connection = { id: string; kind: string; name: string; tried?: string; read?: string; problem?: string; says?: string[] };
export type MoneyFile = { id: string; kind: FileKind; name: string; account_id?: string; added: number; known: number; at: string };
export type CategorySum = { category: string; spent_cents: number; budget_cents?: number; rows: number };
export type PayRow = { day: string; worker: string; gross_cents?: number; net_cents?: number; tax_cents?: number };
export type Payroll = { day: string; last: PayRow[]; year: string; year_gross_cents: number; year_net_cents: number; year_tax_cents: number };

export type Overview = {
  month: string;
  months: string[];
  currency: string;
  in_cents: number;
  spent_cents: number;
  /** What the month before had spent: by the same day while the month runs. */
  before_cents: number;
  categories: CategorySum[];
  wallet?: { in_cents: number; out_cents: number };
  payroll?: Payroll;
  accounts: Account[];
  connections: Connection[];
  imports: MoneyFile[];
  today: string;
  reading: boolean;
  offered: string[];
  hosted: boolean;
};

export type Row = {
  id: string;
  account_id: string;
  account: string;
  day: string;
  cents: number;
  payee: string;
  memo?: string;
  category?: string;
  category_by?: string;
  note?: string;
  /** Why it is in no total: a move between accounts, or the other half of one purchase. */
  counts_as?: "transfer" | "same";
  with?: string;
};

export type RowPage = { rows: Row[]; next?: string };
export type Rule = { words: string; category: string };
export type FileKind = "statement" | "venmo" | "payroll";

export type FileRead = {
  kind: FileKind;
  rows: number;
  left: number;
  in_cents: number;
  out_cents: number;
  first: { day: string; payee: string; cents: number }[];
  kept?: MoneyFile;
};

const base = "/api/v1/money";
const one = (what: string, id: string) => `${base}/${what}/${encodeURIComponent(id)}`;

/** A list the server left empty may be null. */
const list = <T>(v: T[] | null | undefined): T[] => v ?? [];

export async function getMoney(month = ""): Promise<Overview> {
  const data = (await call("GET", month ? `${base}?month=${encodeURIComponent(month)}` : base)) as Overview | undefined;
  if (!data || typeof data.month !== "string") throw new ApiError("not-ready", 200);
  return {
    ...data,
    months: list(data.months),
    categories: list(data.categories),
    accounts: list(data.accounts),
    connections: list(data.connections),
    imports: list(data.imports),
    offered: list(data.offered),
  };
}

export type Find = { month?: string; account?: string; category?: string; none?: boolean; q?: string; before?: string };

export async function getRows(f: Find): Promise<RowPage> {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(f)) if (v) q.set(k, String(v));
  const data = (await call("GET", `${base}/rows?${q}`)) as RowPage | undefined;
  return { rows: list(data?.rows), next: data?.next };
}

export async function changeRow(id: string, change: { category?: string; always?: boolean; note?: string }): Promise<void> {
  await call("PATCH", one("rows", id), change);
}

export async function changeAccount(id: string, change: { name?: string; kind?: AccountKind; due_day?: number; counted?: boolean }): Promise<void> {
  await call("PATCH", one("accounts", id), change);
}

export async function removeAccount(id: string): Promise<void> {
  await call("DELETE", one("accounts", id));
}

export async function connectFeed(setupToken: string): Promise<void> {
  await call("POST", `${base}/connections`, { setup_token: setupToken });
}

export async function disconnectFeed(id: string): Promise<void> {
  await call("DELETE", one("connections", id));
}

/** Reads the feeds now, in the background. */
export async function readFeeds(): Promise<void> {
  let res: Response;
  try {
    res = await fetch(`${base}/read`, { method: "POST", credentials: "same-origin", headers: { Accept: "application/json" } });
  } catch {
    throw new ApiError("not-ready", 0);
  }
  if (!res.ok) throw await errorFrom(res);
}

export type FileInto = { flip: boolean; look?: boolean; account?: string; newAccount?: string; kind?: AccountKind };

/** Reads a file, and keeps it unless it is only a look. */
export async function sendMoneyFile(file: File, into: FileInto): Promise<FileRead> {
  const q = new URLSearchParams({ name: file.name });
  if (into.look) q.set("look", "true");
  if (into.flip) q.set("flip", "true");
  if (into.account) q.set("account", into.account);
  if (into.newAccount) q.set("new_account", into.newAccount);
  if (into.kind) q.set("kind", into.kind);
  let res: Response;
  try {
    res = await fetch(`${base}/files?${q}`, {
      method: "POST",
      credentials: "same-origin",
      headers: { Accept: "application/json", "Content-Type": "application/octet-stream" },
      body: file,
    });
  } catch {
    throw new ApiError("not-ready", 0);
  }
  if (!res.ok) throw await errorFrom(res);
  const data = (await res.json()) as FileRead;
  return { ...data, first: list(data.first) };
}

export async function takeBackFile(id: string): Promise<void> {
  await call("DELETE", one("files", id));
}

export async function setBudget(category: string, month: string, cents: number): Promise<void> {
  await call("PUT", `${base}/budgets`, { category, month, cents });
}

export async function getRules(): Promise<Rule[]> {
  return list(((await call("GET", `${base}/rules`)) as { rules?: Rule[] } | undefined)?.rules);
}

export async function removeRule(words: string): Promise<void> {
  await call("DELETE", one("rules", words));
}
