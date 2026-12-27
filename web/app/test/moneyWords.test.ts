import { test } from "node:test";
import assert from "node:assert/strict";
import { about, accountLine, balanceWords, barEnd, barPercent, beforeWords, besideMonth, budgetWords, byDay, centsFrom, dayName, dollars, leftOut, monthName, nextPayment } from "../src/moneyWords.ts";
import type { Account, Row } from "../src/moneyCalls.ts";

// Every name and amount is invented.

test("an amount is said in dollars and cents, and read back the same", () => {
  assert.equal(dollars(123456789), "$1,234,567.89");
  assert.equal(dollars(-5), "-$0.05");
  assert.equal(dollars(100000, "CAD"), "CAD 1,000.00");
  assert.equal(about(-149), "-$1");
  assert.equal(about(-20), "$0");
  assert.equal(centsFrom("$1,250"), 125000);
  assert.equal(centsFrom("40.5"), 4050);
  assert.equal(centsFrom("19.99"), 1999);
  assert.equal(centsFrom(""), 0);
  for (const no of ["-4", "4.999", "lots", "1.2.3"]) assert.equal(centsFrom(no), undefined, no);
});

test("days and months are said shortly", () => {
  assert.equal(monthName("2026-03"), "March 2026");
  assert.equal(dayName("2026-03-05", "2026-03-20"), "Mar 5");
  assert.equal(dayName("2025-12-31", "2026-03-20"), "Dec 31, 2025");
  assert.equal(dayName("2026-03-20", "2026-03-20"), "Today");
  assert.deepEqual(besideMonth({ month: "2026-02", months: ["2026-03", "2026-02", "2025-11"] }), { back: "2025-11", on: "2026-03" });
  assert.deepEqual(besideMonth({ month: "2026-03", months: ["2026-03"] }), { back: undefined, on: undefined });
});

test("the month is set against the one before by the same day while it runs", () => {
  const o = { month: "2026-03", today: "2026-03-20", spent_cents: 90000, before_cents: 100000, currency: "USD" };
  assert.equal(beforeWords(o), "$100 less than by this day last month");
  assert.equal(beforeWords({ ...o, today: "2026-04-02", spent_cents: 125000 }), "$250 more than the month before");
  assert.equal(beforeWords({ ...o, spent_cents: 100020 }), "The same as by this day last month");
  assert.equal(beforeWords({ ...o, before_cents: 0 }), "");
});

test("every category's bar is on one scale", () => {
  const list = [{ category: "Groceries", spent_cents: 5000, budget_cents: 20000, rows: 2 }, { category: "", spent_cents: 10000, rows: 1 }, { category: "Home", spent_cents: -500, rows: 1 }];
  const end = barEnd(list);
  assert.equal(end, 20000);
  assert.deepEqual(list.map((c) => barPercent(c.spent_cents, end)), [25, 50, 0]);
  assert.equal(barEnd([]), 1);
  assert.deepEqual(budgetWords(list[0]!), { words: "$150.00 left", over: false });
  assert.deepEqual(budgetWords({ ...list[0]!, spent_cents: 20050 }), { words: "$0.50 over", over: true });
  assert.equal(budgetWords(list[1]!).words, "");
});

test("an account says what it is, what it owes and when", () => {
  const card: Account = { id: "a", name: "Example Card", org: "Example Bank", kind: "card", currency: "USD", balance_cents: -6137, due: "2026-03-25", counted: true };
  assert.equal(balanceWords(card), "$61.37 owed");
  assert.equal(balanceWords({ ...card, kind: "bank" }), "-$61.37");
  assert.equal(balanceWords({ ...card, balance_cents: undefined }), "");
  assert.equal(accountLine(card, "2026-03-20"), "Example Bank · Credit card · due Mar 25");
  assert.equal(accountLine({ ...card, counted: false, due: "2026-03-20" }, "2026-03-20"), "Example Bank · Credit card · due today · not in the totals");
  assert.equal(nextPayment({ accounts: [card, { ...card, id: "b", due: "2026-03-22" }, { ...card, id: "c", due: undefined }] })?.id, "b");
});

test("a row in no total says why, and rows are under their days", () => {
  assert.equal(leftOut({ counts_as: "transfer" }), "Moved between accounts");
  assert.equal(leftOut({ counts_as: "same" }), "Counted once already");
  assert.equal(leftOut({}), "");
  const r = (id: string, day: string) => ({ id, day }) as Row;
  assert.deepEqual(byDay([r("1", "2026-03-05"), r("2", "2026-03-05"), r("3", "2026-03-04")]).map((d) => d.rows.length), [2, 1]);
});
