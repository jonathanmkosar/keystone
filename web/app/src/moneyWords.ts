// The words and sums of the Money page and its card on the new chat screen
// (P30). Amounts are whole cents, and are only made into words here.

import type { Account, AccountKind, CategorySum, Overview, Row } from "./moneyCalls";

export const kindWords: Record<AccountKind, string> = { bank: "Bank account", card: "Credit card", wallet: "Wallet", savings: "Savings", loan: "Loan", investment: "Investment" };
export const kinds = Object.keys(kindWords) as AccountKind[];

/** The category that takes a row out of every total. */
export const transfer = "Transfer";

const group = (n: number) => String(n).replace(/\B(?=(\d{3})+(?!\d))/g, ",");

/** 123456 is $1,234.56. Another currency is said by its code. */
export function dollars(cents: number, currency = "USD"): string {
  const all = Math.abs(cents);
  const words = `${group(Math.floor(all / 100))}.${String(all % 100).padStart(2, "0")}`;
  return `${cents < 0 ? "-" : ""}${currency === "USD" ? "$" : `${currency} `}${words}`;
}

/** Whole dollars, for a large number. */
export function about(cents: number, currency = "USD"): string {
  const whole = Math.round(Math.abs(cents) / 100);
  return `${cents < 0 && whole > 0 ? "-" : ""}${currency === "USD" ? "$" : `${currency} `}${group(whole)}`;
}

/** What a person typed, in cents: "1,250", "$40.5" or "40.50". Undefined for what is not an amount. */
export function centsFrom(text: string): number | undefined {
  const t = text.replace(/[$,\s]/g, "");
  if (t === "") return 0;
  const m = /^(\d{1,9})(?:\.(\d{1,2}))?$/.exec(t);
  return m ? Number(m[1]) * 100 + Number((m[2] ?? "").padEnd(2, "0")) : undefined;
}

const months = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];

/** "2026-03" is March 2026. */
export function monthName(month: string): string {
  const [y, m] = month.split("-");
  return `${months[Number(m) - 1] ?? ""} ${y}`;
}

/** "2026-03-05" is Mar 5, with the year when it is not today's. */
export function dayName(day: string, today: string): string {
  if (day === today) return "Today";
  const [y, m, d] = day.split("-");
  const words = `${(months[Number(m) - 1] ?? "").slice(0, 3)} ${Number(d)}`;
  return y === today.slice(0, 4) ? words : `${words}, ${y}`;
}

/** The months on either side that have something in them. */
export function besideMonth(o: Pick<Overview, "month" | "months">): { back?: string; on?: string } {
  const all = [...o.months].sort();
  return { back: all.filter((m) => m < o.month).pop(), on: all.find((m) => m > o.month) };
}

/** How this month stands against the one before. Empty when there is nothing to stand against. */
export function beforeWords(o: Pick<Overview, "month" | "today" | "spent_cents" | "before_cents" | "currency">): string {
  if (o.before_cents <= 0) return "";
  const than = o.today.startsWith(o.month) ? "than by this day last month" : "than the month before";
  const by = o.spent_cents - o.before_cents;
  if (Math.abs(by) < 100) return o.today.startsWith(o.month) ? "The same as by this day last month" : "The same as the month before";
  return `${about(Math.abs(by), o.currency)} ${by < 0 ? "less" : "more"} ${than}`;
}

/** The end of the scale every category's bar is drawn on, so their lengths can be compared. */
export function barEnd(list: CategorySum[]): number {
  return Math.max(1, ...list.map((c) => Math.max(c.spent_cents, c.budget_cents ?? 0)));
}

export function barPercent(cents: number, end: number): number {
  return Math.min(100, Math.max(0, (cents / end) * 100));
}

/** A category's budget, in words. */
export function budgetWords(c: CategorySum, currency = "USD"): { words: string; over: boolean } {
  if (!c.budget_cents) return { words: "", over: false };
  const left = c.budget_cents - c.spent_cents;
  return left < 0 ? { words: `${dollars(-left, currency)} over`, over: true } : { words: `${dollars(left, currency)} left`, over: false };
}

export const categoryName = (c: string) => (c === "" ? "No category" : c);

/** What an account owes or holds. A card's balance below zero is owed. */
export function balanceWords(a: Pick<Account, "kind" | "balance_cents" | "currency">): string {
  if (a.balance_cents === undefined) return "";
  const owes = (a.kind === "card" || a.kind === "loan") && a.balance_cents < 0;
  return owes ? `${dollars(-a.balance_cents, a.currency)} owed` : dollars(a.balance_cents, a.currency);
}

/** The line under an account's name. */
export function accountLine(a: Account, today: string): string {
  const parts = [kindWords[a.kind] ?? a.kind];
  if (a.org && a.org !== a.name) parts.unshift(a.org);
  if (a.due) parts.push(a.due === today ? "due today" : `due ${dayName(a.due, today)}`);
  if (!a.counted) parts.push("not in the totals");
  return parts.join(" · ");
}

/** Why a transaction is in no total. Empty for one that is. */
export function leftOut(r: Pick<Row, "counts_as">): string {
  if (r.counts_as === "transfer") return "Moved between accounts";
  if (r.counts_as === "same") return "Counted once already";
  return "";
}

/** The next payment due, for the card on the new chat screen. */
export function nextPayment(o: Pick<Overview, "accounts">): Account | undefined {
  return o.accounts.filter((a) => a.due).sort((a, b) => (a.due! < b.due! ? -1 : 1))[0];
}

/** Rows under their days, in the order they came. */
export function byDay(rows: Row[]): { day: string; rows: Row[] }[] {
  const out: { day: string; rows: Row[] }[] = [];
  for (const r of rows) {
    const last = out[out.length - 1];
    if (last && last.day === r.day) last.rows.push(r);
    else out.push({ day: r.day, rows: [r] });
  }
  return out;
}
