// The Money page (P30, docs/architecture/money.md): a month's spending by
// category, every account, and the transactions behind them, from the feeds
// and files the person added. It reads and never pays. There is no mockup,
// so it has the Scheduled screen's cards and is provisional.

import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { Link } from "react-router";
import { ApiError } from "./api";
import { Icon } from "./Icon";
import { Info } from "./Info";
import { AddMoney } from "./MoneyAdd";
import {
  changeAccount,
  changeRow,
  disconnectFeed,
  getMoney,
  getRows,
  getRules,
  readFeeds,
  removeAccount,
  removeRule,
  setBudget,
  takeBackFile,
  type Account,
  type AccountKind,
  type CategorySum,
  type Find,
  type Overview,
  type Row,
  type RowPage,
  type Rule,
} from "./moneyCalls";
import { about, accountLine, balanceWords, barEnd, barPercent, beforeWords, besideMonth, budgetWords, byDay, categoryName, centsFrom, dayName, dollars, kindWords, kinds, leftOut, monthName, transfer } from "./moneyWords";
import "./scheduled.css";
import "./money.css";

/** How often the page looks again while a feed is being read. */
const watchEvery = 2000;

export function said(e: unknown, fallback: string): string {
  if (e instanceof ApiError) {
    if (e.said && e.status >= 400 && e.status < 500 && e.status !== 404) {
      const t = e.said.trim();
      return t.charAt(0).toUpperCase() + t.slice(1) + (/[.!?]$/.test(t) ? "" : ".");
    }
    if (e.kind === "not-ready") return "The server did not answer. Check that it is running.";
  }
  return fallback;
}

type Act = (run: () => Promise<void>, fallback: string) => Promise<boolean>;

/** One category: its bar, what was spent, and its budget, which a press on the pencil changes. */
function Category({ c, o, end, chosen, onChoose, act }: { c: CategorySum; o: Overview; end: number; chosen: boolean; onChoose: () => void; act: Act }) {
  const [editing, setEditing] = useState(false);
  const [text, setText] = useState("");
  const budget = budgetWords(c, o.currency);
  const cents = centsFrom(text);
  async function save(e: FormEvent) {
    e.preventDefault();
    if (cents === undefined) return;
    if (await act(() => setBudget(c.category, o.month, cents), "The budget could not be saved.")) setEditing(false);
  }
  return (
    <li className={chosen ? "money-cat is-chosen" : "money-cat"}>
      <button type="button" className="money-cat-main" aria-pressed={chosen} onClick={onChoose}>
        <span className="money-cat-top">
          <span className="money-cat-name">{categoryName(c.category)}</span>
          <span className="money-num">{dollars(c.spent_cents, o.currency)}</span>
        </span>
        <span className="money-bar" aria-hidden="true">
          <span className={budget.over ? "money-bar-fill is-over" : "money-bar-fill"} style={{ width: `${barPercent(c.spent_cents, end)}%` }} />
          {c.budget_cents ? <span className="money-bar-mark" style={{ left: `${barPercent(c.budget_cents, end)}%` }} /> : null}
        </span>
        <span className="money-cat-under">
          <span>{c.rows === 1 ? "1 transaction" : `${c.rows} transactions`}</span>
          {budget.words && (
            <span className={budget.over ? "is-over" : undefined}>
              {budget.words} of {dollars(c.budget_cents ?? 0, o.currency)}
            </span>
          )}
        </span>
      </button>
      {c.category !== "" && (
        <button type="button" className="icon-button" aria-label={`Budget for ${c.category}`} aria-expanded={editing} title="Budget" onClick={() => (setText(c.budget_cents ? dollars(c.budget_cents).slice(1) : ""), setEditing(!editing))}>
          <Icon name="pencil" size={18} />
        </button>
      )}
      {editing && (
        <form className="money-inline" onSubmit={save}>
          <label className="field">
            <span className="field-label">Each month from {monthName(o.month)}, empty for none</span>
            <input className="input" inputMode="decimal" autoFocus value={text} placeholder="0.00" onChange={(e) => setText(e.target.value)} />
          </label>
          <button type="submit" className="button button-primary" disabled={cents === undefined}>
            Save
          </button>
        </form>
      )}
    </li>
  );
}

function AccountRow({ a, today, act }: { a: Account; today: string; act: Act }) {
  const [open, setOpen] = useState(false);
  const [sure, setSure] = useState(false);
  const [name, setName] = useState(a.name);
  const [due, setDue] = useState(a.due_day ? String(a.due_day) : "");
  const change = (what: Parameters<typeof changeAccount>[1]) => act(() => changeAccount(a.id, what), "The account could not be changed.");
  const day = due.trim() === "" ? 0 : Number(due);
  const dayIs = Number.isInteger(day) && day >= 0 && day <= 31;
  return (
    <li className="money-account">
      <button type="button" className="sched-line money-line" aria-expanded={open} onClick={() => setOpen(!open)}>
        <span className="money-line-words">
          <span className="money-line-name">{a.name}</span>
          <span className="money-line-under">{accountLine(a, today)}</span>
          {a.stale && <span className="money-line-under is-over">Out of date{a.through ? `: last seen ${dayName(a.through, today)}` : ""}</span>}
        </span>
        <span className="money-num">{balanceWords(a)}</span>
      </button>
      {open && (
        <div className="money-open">
          <form
            className="money-inline"
            onSubmit={(e) => {
              e.preventDefault();
              void change({ name: name.trim(), due_day: day });
            }}
          >
            <label className="field">
              <span className="field-label">Name</span>
              <input className="input" value={name} onChange={(e) => setName(e.target.value)} />
            </label>
            {(a.kind === "card" || a.kind === "loan") && (
              <label className="field money-short">
                <span className="field-label">Due on day</span>
                <input className="input" inputMode="numeric" value={due} placeholder="None" onChange={(e) => setDue(e.target.value)} />
              </label>
            )}
            <button type="submit" className="button" disabled={name.trim() === "" || !dayIs || (name.trim() === a.name && day === (a.due_day ?? 0))}>
              Save
            </button>
          </form>
          <div className="money-inline">
            <label className="field">
              <span className="field-label">Kind</span>
              <select className="input" value={a.kind} onChange={(e) => void change({ kind: e.target.value as AccountKind })}>
                {kinds.map((k) => (
                  <option key={k} value={k}>
                    {kindWords[k]}
                  </option>
                ))}
              </select>
            </label>
            <label className="money-check">
              <input type="checkbox" checked={a.counted} onChange={(e) => void change({ counted: e.target.checked })} /> In the totals
            </label>
            {sure ? (
              <>
                <button type="button" className="button money-danger" onClick={() => void act(() => removeAccount(a.id), "The account could not be deleted.")}>
                  Delete it and its transactions
                </button>
                <button type="button" className="button" onClick={() => setSure(false)}>
                  Keep
                </button>
              </>
            ) : (
              <button type="button" className="button" onClick={() => setSure(true)}>
                Delete
              </button>
            )}
          </div>
        </div>
      )}
    </li>
  );
}

function RowLine({ r, o, currency, act }: { r: Row; o: Overview; currency: string; act: Act }) {
  const [open, setOpen] = useState(false);
  const [category, setCategory] = useState(r.category ?? "");
  const [always, setAlways] = useState(false);
  const [note, setNote] = useState(r.note ?? "");
  const out = leftOut(r);
  const under = [out || r.category || (r.cents > 0 ? "" : categoryName("")), r.account, r.note].filter(Boolean).join(" · ");
  async function save(e: FormEvent) {
    e.preventDefault();
    const change: Parameters<typeof changeRow>[1] = {};
    if (category.trim() !== (r.category ?? "") || always) {
      change.category = category.trim();
      change.always = always;
    }
    if (note.trim() !== (r.note ?? "")) change.note = note.trim();
    if (await act(() => changeRow(r.id, change), "The transaction could not be changed.")) setOpen(false);
  }
  return (
    <li>
      <button type="button" className="sched-line money-line" aria-expanded={open} onClick={() => setOpen(!open)}>
        <span className="money-line-words">
          <span className="money-line-name">{r.payee}</span>
          <span className="money-line-under">{under}</span>
        </span>
        <span className={`money-num${r.cents > 0 ? " is-in" : ""}${out ? " is-out" : ""}`}>
          {r.cents > 0 ? "+" : ""}
          {dollars(r.cents, currency)}
        </span>
      </button>
      {open && (
        <form className="money-open money-inline" onSubmit={save}>
          {r.memo && <p className="money-memo">{r.memo}</p>}
          <label className="field">
            <span className="field-label">Category</span>
            <input className="input" list="money-categories" value={category} placeholder="No category" onChange={(e) => setCategory(e.target.value)} />
          </label>
          <label className="field">
            <span className="field-label">Note</span>
            <input className="input" value={note} onChange={(e) => setNote(e.target.value)} />
          </label>
          <label className="money-check">
            <input type="checkbox" checked={always} disabled={category.trim() === ""} onChange={(e) => setAlways(e.target.checked)} /> Always for {r.payee}
          </label>
          <button type="submit" className="button button-primary" disabled={!always && category.trim() === (r.category ?? "") && note.trim() === (r.note ?? "")}>
            Save
          </button>
          {!o.offered.includes(transfer) && category.trim() === transfer && <p className="money-memo">It is left out of every total.</p>}
        </form>
      )}
    </li>
  );
}

/** The feeds, the files and the payees with a category of their own. */
function Sources({ o, rules, act }: { o: Overview; rules: Rule[]; act: Act }) {
  if (o.connections.length + o.imports.length + rules.length === 0) return null;
  return (
    <section>
      <h2 className="sched-label">Where it comes from</h2>
      <ul className="sched-card money-list">
        {o.connections.map((c) => (
          <li key={c.id} className="sched-line money-line">
            <span className="money-line-words">
              <span className="money-line-name">{c.name}</span>
              <span className={c.problem ? "money-line-under is-over" : "money-line-under"}>{c.problem || (c.read ? `Read ${new Date(c.read).toLocaleString([], { dateStyle: "medium", timeStyle: "short" })}` : "Not read yet")}</span>
              {c.says?.map((s) => (
                <span key={s} className="money-line-under">
                  {s}
                </span>
              ))}
            </span>
            <button type="button" className="button" onClick={() => void act(() => disconnectFeed(c.id), "It could not be disconnected.")}>
              Disconnect
            </button>
          </li>
        ))}
        {o.imports.map((f) => (
          <li key={f.id} className="sched-line money-line">
            <span className="money-line-words">
              <span className="money-line-name">{f.name || "A file"}</span>
              <span className="money-line-under">
                {f.added} added{f.known > 0 ? `, ${f.known} there already` : ""}
              </span>
            </span>
            <button type="button" className="button" onClick={() => void act(() => takeBackFile(f.id), "It could not be taken back.")}>
              Take back
            </button>
          </li>
        ))}
        {rules.map((r) => (
          <li key={r.words} className="sched-line money-line">
            <span className="money-line-words">
              <span className="money-line-name">{r.words}</span>
              <span className="money-line-under">Always {r.category}</span>
            </span>
            <button type="button" className="button" onClick={() => void act(() => removeRule(r.words), "The rule could not be removed.")}>
              Remove
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}

const noFind: Find = {};

export function Money({ onSignedOut }: { onSignedOut: () => void }) {
  const [month, setMonth] = useState("");
  const [o, setO] = useState<Overview>();
  const [rules, setRules] = useState<Rule[]>([]);
  const [find, setFind] = useState<Find>(noFind);
  const [words, setWords] = useState("");
  const [page, setPage] = useState<RowPage>();
  const [adding, setAdding] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const asked = useRef(0);
  const rowsAsked = useRef(0);

  const failed = useCallback(
    (e: unknown, fallback: string) => {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(said(e, fallback));
    },
    [onSignedOut],
  );

  const load = useCallback(async () => {
    const n = ++asked.current;
    try {
      const [got, theirs] = await Promise.all([getMoney(month), getRules()]);
      if (n !== asked.current) return;
      setO(got);
      setRules(theirs);
    } catch (e) {
      if (n === asked.current) failed(e, "Your money could not be read.");
    }
  }, [month, failed]);

  const shown = o?.month ?? "";
  const loadRows = useCallback(async () => {
    if (shown === "") return;
    const n = ++rowsAsked.current;
    try {
      const got = await getRows({ ...find, month: shown });
      if (n === rowsAsked.current) setPage(got);
    } catch (e) {
      if (n === rowsAsked.current) failed(e, "The transactions could not be read.");
    }
  }, [shown, find, failed]);

  useEffect(() => void load(), [load]);
  useEffect(() => void loadRows(), [loadRows]);
  // What is typed is looked for once the typing rests.
  useEffect(() => {
    const t = setTimeout(() => setFind((f) => ((f.q ?? "") === words.trim() ? f : { ...f, q: words.trim() })), 250);
    return () => clearTimeout(t);
  }, [words]);
  const reading = o?.reading === true;
  useEffect(() => {
    if (!reading) return;
    const t = setInterval(() => void load(), watchEvery);
    return () => {
      clearInterval(t);
      void loadRows();
    };
  }, [reading, load, loadRows]);

  const act: Act = async (run, fallback) => {
    setBusy(true);
    setError("");
    try {
      await run();
      await Promise.all([load(), loadRows()]);
      return true;
    } catch (e) {
      failed(e, fallback);
      return false;
    } finally {
      setBusy(false);
    }
  };

  async function more() {
    if (!page?.next) return;
    const n = rowsAsked.current;
    try {
      const got = await getRows({ ...find, month: shown, before: page.next });
      if (n === rowsAsked.current) setPage({ rows: [...page.rows, ...got.rows], next: got.next });
    } catch (e) {
      failed(e, "The transactions could not be read.");
    }
  }

  if (!o) {
    return (
      <div className="money">
        {error ? (
          <p className="form-error" role="alert">
            {error}
          </p>
        ) : (
          <p className="quiet" role="status">
            Reading your money.
          </p>
        )}
      </div>
    );
  }

  const empty = o.accounts.length === 0 && o.connections.length === 0 && !o.payroll;
  const beside = besideMonth(o);
  const end = barEnd(o.categories);
  const theirMonth = beforeWords(o);
  const currencyOf = new Map(o.accounts.map((a) => [a.id, a.currency]));
  const chosen = (c: CategorySum) => (c.category === "" ? find.none === true : find.category === c.category);
  const choose = (c: CategorySum) => setFind((f) => (chosen(c) ? { q: f.q } : c.category === "" ? { q: f.q, none: true } : { q: f.q, category: c.category }));
  const go = (m?: string) => {
    if (!m) return;
    setPage(undefined);
    setMonth(m);
  };
  const about0 = (
    <Info
      title="Money"
      points={[
        "Keystone only reads. Nothing here can pay, send or move money.",
        "A purchase that two accounts report counts once, and a move between your accounts is not spending.",
        o.hosted ? "Any model may read this when you ask about it in a chat." : "Only a model on your own machines may read this when you ask about it in a chat.",
        <>
          How often accounts are read, and which models may read them, are in <Link to="/settings/money">Settings</Link>.
        </>,
      ]}
    />
  );

  return (
    <div className="money">
      <div className="money-head">
        <div className="money-month">
          <button type="button" className="icon-button" aria-label="The month before" disabled={!beside.back} onClick={() => go(beside.back)}>
            <span className="money-back"><Icon name="chevron" /></span>
          </button>
          <h1 className="money-month-name">{monthName(o.month)}</h1>
          <button type="button" className="icon-button" aria-label="The month after" disabled={!beside.on} onClick={() => go(beside.on)}>
            <span className="money-on"><Icon name="chevron" /></span>
          </button>
          {about0}
        </div>
        <div className="sched-actions">
          {o.connections.length > 0 && (
            <button type="button" className="button" disabled={busy || reading} onClick={() => void act(readFeeds, "Your accounts could not be read.")}>
              {reading ? "Reading" : "Refresh"}
            </button>
          )}
          {!empty && (
            <button type="button" className="button" aria-expanded={adding} onClick={() => setAdding(!adding)}>
              <Icon name="plus" size={18} /> Add
            </button>
          )}
        </div>
      </div>
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      {(empty || adding) && <AddMoney accounts={o.accounts} onDone={() => (setAdding(false), void load(), void loadRows())} onSignedOut={onSignedOut} />}

      {!empty && (
        <>
          <section className="money-sum" aria-label="This month">
            <p className="money-spent">
              <span className="money-big">{dollars(o.spent_cents, o.currency)}</span> spent
            </p>
            {theirMonth && <p className="quiet">{theirMonth}</p>}
            <dl className="money-facts">
              <div>
                <dt>Came in</dt>
                <dd>{about(o.in_cents, o.currency)}</dd>
              </div>
              {o.wallet && (
                <div>
                  <dt>Wallets, in and out</dt>
                  <dd>
                    {about(o.wallet.in_cents, o.currency)} and {about(o.wallet.out_cents, o.currency)}
                  </dd>
                </div>
              )}
              {o.payroll && (
                <div>
                  <dt>Payroll in {o.payroll.year}, before tax</dt>
                  <dd>{about(o.payroll.year_gross_cents)}</dd>
                </div>
              )}
            </dl>
          </section>

          <div className="money-columns">
            {o.categories.length > 0 && (
              <section>
                <h2 className="sched-label">Spending</h2>
                <ul className="sched-card money-list">
                  {o.categories.map((c) => (
                    <Category key={c.category} c={c} o={o} end={end} chosen={chosen(c)} onChoose={() => choose(c)} act={act} />
                  ))}
                </ul>
              </section>
            )}
            <div className="money-beside">
            {o.accounts.length > 0 && (
              <section>
                <h2 className="sched-label">Accounts</h2>
                <ul className="sched-card money-list">
                  {o.accounts.map((a) => (
                    <AccountRow key={`${a.id} ${a.name} ${a.due_day ?? 0}`} a={a} today={o.today} act={act} />
                  ))}
                </ul>
              </section>
            )}
            {o.payroll && (
              <section>
                <h2 className="sched-label">Payroll on {dayName(o.payroll.day, o.today)}</h2>
                <ul className="sched-card money-list">
                  {o.payroll.last.map((p) => (
                    <li key={p.worker} className="sched-line money-line">
                      <span className="money-line-words">
                        <span className="money-line-name">{p.worker}</span>
                        {p.net_cents !== undefined && <span className="money-line-under">{dollars(p.net_cents)} after tax</span>}
                      </span>
                      <span className="money-num">{p.gross_cents === undefined ? "" : dollars(p.gross_cents)}</span>
                    </li>
                  ))}
                </ul>
              </section>
            )}
            </div>
          </div>

          <section>
            <h2 className="sched-label">Transactions</h2>
            <div className="money-find">
              <input className="input" type="search" aria-label="Search transactions" placeholder="Search" value={words} onChange={(e) => setWords(e.target.value)} />
              <select className="input" aria-label="Account" value={find.account ?? ""} onChange={(e) => setFind((f) => ({ ...f, account: e.target.value }))}>
                <option value="">Every account</option>
                {o.accounts.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.name}
                  </option>
                ))}
              </select>
              {(find.category || find.none) && (
                <button type="button" className="button" onClick={() => setFind((f) => ({ ...f, category: "", none: false }))}>
                  {categoryName(find.category ?? "")} <Icon name="close" size={16} />
                </button>
              )}
            </div>
            <datalist id="money-categories">
              {[...o.offered.filter((c) => c !== transfer), transfer].map((c) => (
                <option key={c} value={c} />
              ))}
            </datalist>
            {page && page.rows.length === 0 && <p className="sched-card money-none">No transactions here.</p>}
            {page &&
              byDay(page.rows).map((d) => (
                <div key={d.day} className="money-day">
                  <h3 className="sched-label">{dayName(d.day, o.today)}</h3>
                  <ul className="sched-card money-list">
                    {d.rows.map((r) => (
                      <RowLine key={`${r.id} ${r.category ?? ""} ${r.note ?? ""}`} r={r} o={o} currency={currencyOf.get(r.account_id) ?? o.currency} act={act} />
                    ))}
                  </ul>
                </div>
              ))}
            {page?.next && (
              <button type="button" className="button money-more" onClick={() => void more()}>
                Show more
              </button>
            )}
          </section>
          <Sources o={o} rules={rules} act={act} />
        </>
      )}
    </div>
  );
}
