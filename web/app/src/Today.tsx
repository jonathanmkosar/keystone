// The Today page (P22-09, docs/architecture/brief.md): the morning brief,
// and beside it the goals and promises it is written from (P22-07). There is
// no mockup, so it has the Money page's cards and is provisional.

import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { Link, NavLink, useNavigate } from "react-router";
import { ApiError } from "./api";
import {
  addState,
  clearCheck,
  askBrief,
  changeState,
  getBrief,
  getCheck,
  getLeft,
  getState,
  getStopped,
  letBack,
  markCheck,
  tapBrief,
  wantLeft,
  writeBrief,
  type BriefItem,
  type Check,
  type CheckItem,
  type LeftOut,
  type StateItem,
  type StateList,
  type Stopped,
  type Tap,
  type Today as Got,
} from "./briefCalls";
import { DoneList } from "./Done";
import { Icon } from "./Icon";
import { Brief } from "./Info";
import { said } from "./Money";
import { besideWords, cardWords, checkChoices, checkWords, daysUntil, leftIn, leftWords, longDay, markWords, noBriefWords, partsOf, saidWords, sourcesWords, stateGroups, stopChoices, underWords, useWords } from "./todayWords";
import { useViews } from "./viewsCalls";
import "./scheduled.css";
import "./skills.css";
import "./money.css";
import "./today.css";

type Out = { onSignedOut: () => void };

/** Runs a call one at a time and says what went wrong. */
function useAct(onSignedOut: () => void) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const failed = useCallback(
    (e: unknown, fallback: string) => {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(said(e, fallback));
    },
    [onSignedOut],
  );
  const act = useCallback(
    async (run: () => Promise<void>, fallback: string) => {
      setBusy(true);
      setError("");
      try {
        await run();
        return true;
      } catch (e) {
        failed(e, fallback);
        return false;
      } finally {
        setBusy(false);
      }
    },
    [failed],
  );
  return { busy, error, act, failed };
}

const doneWords: Record<string, string> = { done: "Done", stopped: "Not in later briefs" };

type LineProps = {
  item: BriefItem;
  today: string;
  busy: boolean;
  onTap: (tap: Tap, what?: string) => void;
  onAsk: () => void;
  onUndoNote: () => void;
};

function Line({ item, today, busy, onTap, onAsk, onUndoNote }: LineProps) {
  const asks = item.kind === "ask";
  const said = item.kind === "problem" || item.kind === "note"; // it only tells
  const stops = stopChoices(item);
  const [choosing, setChoosing] = useState(false);
  const event = item.kind === "today" || item.kind === "tomorrow";
  // An event is there to be read, so its buttons wait behind a press.
  const [open, setOpen] = useState(!event);
  return (
    <li className={item.tap ? "today-line is-pressed" : "today-line"}>
      <span className="today-line-top">
        <span className="today-line-words">
          <span className="today-line-name">{item.line}</span>
          {item.detail && <span className="money-line-under">{item.detail}</span>}
          {item.chat_id && (
            <Link className="today-link" to={`/chats/${item.chat_id}`}>
              The chat
            </Link>
          )}
          {item.link && (
            <a className="today-link" href={item.link} target="_blank" rel="noreferrer">
              The message
            </a>
          )}
        </span>
        <span className={item.kind === "overdue" ? "money-num is-over" : "money-num is-out"}>{besideWords(item, today)}</span>
        {event && !item.tap && (
          <button type="button" className="icon-button today-more" aria-label={`More for ${item.line}`} aria-expanded={open} onClick={() => setOpen(!open)}>
            <Icon name="more" size={18} />
          </button>
        )}
      </span>
      {(open || item.tap) && <span className="today-buttons">
        {item.tap ? (
          <>
            <span className="money-line-under">{doneWords[item.tap] ?? ""}</span>
            {/* A problem's own page takes it back; here it was only seen. */}
            <button type="button" className="button" disabled={busy} onClick={() => onTap("")}>
              Undo
            </button>
          </>
        ) : choosing ? (
          <>
            {stops.map((s) => (
              <button
                key={s.what}
                type="button"
                className="button"
                disabled={busy}
                onClick={() => {
                  setChoosing(false);
                  onTap("stopped", s.what);
                }}
              >
                {s.label}
              </button>
            ))}
            <button type="button" className="button" onClick={() => setChoosing(false)}>
              Cancel
            </button>
          </>
        ) : (
          <>
            {!event && !said && (
              <button type="button" className="button" disabled={busy} onClick={() => onTap("done")}>
                {asks ? "Yes" : "Done"}
              </button>
            )}
            {item.kind === "problem" ? (
              <Link className="button" to="/operations">
                Operations
              </Link>
            ) : (
              <button type="button" className="button" disabled={busy} onClick={() => onTap("dismissed")}>
                {asks ? "No" : item.kind === "note" ? "OK" : "Dismiss"}
              </button>
            )}
            {item.kind === "note" && (
              <button type="button" className="button" disabled={busy} onClick={onUndoNote}>
                Bring back
              </button>
            )}
            {!said && (
              <button type="button" className="button" disabled={busy} onClick={onAsk}>
                Ask
              </button>
            )}
            {stops.length > 0 && (
              <button type="button" className="button" disabled={busy} onClick={() => (stops.length > 1 || asks ? setChoosing(true) : onTap("stopped"))}>
                Not again
              </button>
            )}
          </>
        )}
      </span>}
    </li>
  );
}

function Tabs() {
  return (
    <nav className="sx-show skills-tabs" aria-label="Today, your list or what was done">
      <NavLink to="/brief" end className={({ isActive }) => (isActive ? "sx-show-b is-on" : "sx-show-b")}>
        Today
      </NavLink>
      <NavLink to="/brief/list" className={({ isActive }) => (isActive ? "sx-show-b is-on" : "sx-show-b")}>
        Goals and promises
      </NavLink>
      <NavLink to="/brief/done" className={({ isActive }) => (isActive ? "sx-show-b is-on" : "sx-show-b")}>
        Done
      </NavLink>
    </nav>
  );
}

export function TodayPage({ onSignedOut }: Out) {
  const [t, setT] = useState<Got>();
  const [day, setDay] = useState("");
  const { busy, error, act, failed } = useAct(onSignedOut);
  const asked = useRef(0);
  const navigate = useNavigate();

  useEffect(() => {
    const n = ++asked.current;
    getBrief(day).then(
      (got) => n === asked.current && setT(got),
      (e) => n === asked.current && failed(e, "Your brief could not be read."),
    );
  }, [day, failed]);

  if (!t) {
    return <div className="money">{error ? <p className="set-error" role="alert">{error}</p> : <p className="quiet" role="status">Reading your brief…</p>}</div>;
  }
  const shown = day || t.today;
  const parts = partsOf(t.brief?.items ?? []);
  const days = t.days.includes(t.today) ? t.days : [t.today, ...t.days];
  const left = leftIn(t.brief?.items ?? []);
  const line = (i: BriefItem) => (
    <Line
      key={i.kind + i.ref}
      item={i}
      today={t.today}
      busy={busy}
      onTap={(tap, what) => void act(async () => setT(await tapBrief(shown, i, tap, what)), "That could not be saved.")}
      onAsk={() => void act(async () => void navigate(`/chats/${await askBrief(shown, i)}`), "The chat could not be opened.")}
      onUndoNote={() =>
        void act(async () => {
          const [kind, ...ref] = i.ref.split("/");
          await letBack({ kind, ref: ref.join("/") });
          setT(await tapBrief(shown, i, "dismissed"));
        }, "That could not be saved.")
      }
    />
  );
  return (
    <div className="money">
      <Tabs />
      <header className="money-head">
        <h1 className="today-day">{longDay(shown)}</h1>
        <span className="money-month">
          {days.length > 1 && (
            <select className="input today-days" aria-label="Day" value={shown} onChange={(e) => setDay(e.target.value === t.today ? "" : e.target.value)}>
              {days.map((d) => (
                <option key={d} value={d}>
                  {d === t.today ? "Today" : longDay(d)}
                </option>
              ))}
            </select>
          )}
          {shown === t.today && (
            <button type="button" className="button" disabled={busy} onClick={() => void act(async () => setT(await writeBrief()), "The brief could not be written.")}>
              <Icon name="retry" size={18} /> {t.brief ? "Refresh" : "Write it now"}
            </button>
          )}
        </span>
      </header>
      {error && (
        <p className="set-error" role="alert">
          {error}
        </p>
      )}
      {!t.brief ? (
        <div className="set-card set-empty">
          {noBriefWords(t, shown)} <Link to="/settings/brief">Settings</Link>
        </div>
      ) : parts.length === 0 ? (
        <div className="set-card set-empty">Nothing {shown === t.today ? "today" : "that day"}.</div>
      ) : (
        parts.map((p) => (
          <section key={p.name} className="today-part">
            <h2 className="set-subheading">{p.name}</h2>
            <ul className="set-card money-list">
              {p.items.map(line)}
            </ul>
          </section>
        ))
      )}
      {left.length > 0 && (
        <details>
          <summary className="today-closed">No room for these ({left.length})</summary>
          <ul className="set-card money-list">{left.map(line)}</ul>
        </details>
      )}
      {t.sources.length > 0 && (
        <p className="today-sources">
          <span>{sourcesWords(t)}</span> <Link to="/brief/left">What was left out</Link> <Link to="/brief/check">Check the sorting</Link>
        </p>
      )}
    </div>
  );
}

/** The mail that is in no brief, and the one press that says it should have been. */
/** What was done for the person, with Undo (P23-02, Done.tsx). */
export function DonePage({ onSignedOut }: Out) {
  return (
    <div className="money">
      <Tabs />
      <header className="money-head">
        <h1 className="today-day">What was done</h1>
      </header>
      <Brief
        title="What was done"
        short="What your chats changed for you, newest first."
        more={["Undo leaves a thing alone if it was changed since.", "A sent email, and what most connectors do, cannot be undone from here."]}
      />
      <DoneList onSignedOut={onSignedOut} />
    </div>
  );
}

export function LeftPage({ onSignedOut }: Out) {
  const [list, setList] = useState<LeftOut[]>();
  const [wanted, setWanted] = useState<number[]>([]);
  const { busy, error, act, failed } = useAct(onSignedOut);
  useEffect(() => {
    getLeft().then(setList, (e) => failed(e, "What was left out could not be read."));
  }, [failed]);
  if (!list) {
    return <div className="money">{error ? <p className="set-error" role="alert">{error}</p> : <p className="quiet" role="status">Reading what was left out…</p>}</div>;
  }
  return (
    <div className="money">
      <Tabs />
      <header className="money-head">
        <h1 className="today-day">What was left out</h1>
      </header>
      <Brief
        title="What was left out"
        short="Mail of the last three days that is not in your brief."
        more={["“Should have been here” puts it in your brief, and nothing from that sender is filed by a rule again."]}
      />
      {error && (
        <p className="set-error" role="alert">
          {error}
        </p>
      )}
      {list.length === 0 ? (
        <div className="set-card set-empty">Nothing was left out.</div>
      ) : (
        <ul className="set-card money-list">
          {list.map((l) => (
            <li key={l.id} className="today-line">
              <span className="today-line-words">
                <span className="today-who">{l.who}</span>
                <span className="money-line-under">{leftWords(l)}</span>
                <a className="today-link" href={l.link} target="_blank" rel="noreferrer">
                  The message
                </a>
              </span>
              <span className="today-buttons">
                {wanted.includes(l.id) ? (
                  <span className="money-line-under">In your brief</span>
                ) : (
                  <button
                    type="button"
                    className="button"
                    disabled={busy}
                    onClick={() =>
                      void act(async () => {
                        await wantLeft(l.id);
                        setWanted((w) => [...w, l.id]);
                      }, "That could not be saved.")
                    }
                  >
                    Should have been here
                  </button>
                )}
              </span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function CheckRow({ m, busy, onMark }: { m: CheckItem; busy: boolean; onMark: (v: CheckItem["said"] | "") => void }) {
  return (
    <li className="today-line">
      <span className="today-line-words">
        <span className="today-who">
          {m.who}: {m.subject || "No subject"}
        </span>
        <span className="money-line-under">{saidWords(m)}</span>
        <a className="today-link" href={m.link} target="_blank" rel="noreferrer">
          The message
        </a>
      </span>
      <span className="today-buttons">
        {m.mark ? (
          <>
            <span className="money-line-under">{markWords(m)}</span>
            <button type="button" className="button" disabled={busy} onClick={() => onMark("")}>
              Undo
            </button>
          </>
        ) : (
          checkChoices(m).map((v) => (
            <button key={v.verdict} type="button" className="button" disabled={busy} onClick={() => onMark(v.verdict)}>
              {v.label}
            </button>
          ))
        )}
      </span>
    </li>
  );
}

/** Fifty of the person's own messages, each marked right or where it should have gone (P22-12). */
export function CheckPage({ onSignedOut }: Out) {
  const [c, setC] = useState<Check>();
  const { busy, error, act, failed } = useAct(onSignedOut);
  useEffect(() => {
    getCheck().then(setC, (e) => failed(e, "The check could not be read."));
  }, [failed]);
  if (!c) {
    return <div className="money">{error ? <p className="set-error" role="alert">{error}</p> : <p className="quiet" role="status">Reading your mail's sorting…</p>}</div>;
  }
  const row = (m: CheckItem) => <CheckRow key={m.id} m={m} busy={busy} onMark={(v) => void act(async () => setC(await markCheck(m.id, v)), "That could not be saved.")} />;
  const open = c.messages.filter((m) => !m.mark);
  const marked = c.messages.filter((m) => m.mark);
  return (
    <div className="money">
      <Tabs />
      <header className="money-head">
        <h1 className="today-day">Check the sorting</h1>
        {c.marked > 0 && (
          <button type="button" className="button" disabled={busy} onClick={() => void act(async () => setC(await clearCheck()), "That could not be saved.")}>
            Start again
          </button>
        )}
      </header>
      <Brief
        title="Check the sorting"
        short="Did each message go where it should?"
        more={["Fifty of your own messages show whether your model sorts well enough.", "It is good enough when at most 1 in 20 that belong in your brief is left out, and at most 1 in 5 that don't gets in.", "A mark changes nothing about the message, and stays on this Keystone."]}
      />
      {checkWords(c) && <p className="today-sources" role="status">{checkWords(c)}</p>}
      {error && (
        <p className="set-error" role="alert">
          {error}
        </p>
      )}
      {c.messages.length === 0 && <div className="set-card set-empty">No mail has been sorted yet.</div>}
      {open.length > 0 && <ul className="set-card money-list">{open.map(row)}</ul>}
      {marked.length > 0 && (
        <details>
          <summary className="today-closed">Marked ({marked.length})</summary>
          <ul className="set-card money-list">{marked.map(row)}</ul>
        </details>
      )}
      {useWords(c.use) && <p className="today-sources">{useWords(c.use)}</p>}
    </div>
  );
}

type Draft = { words: string; who: string; owes: "goal" | "me" | "them"; due: string };

function Form({ first, save, busy, onSave, onCancel, kindFixed }: { first: Draft; save: string; busy: boolean; onSave: (d: Draft) => void; onCancel: () => void; kindFixed?: boolean }) {
  const [d, setD] = useState(first);
  function submit(e: FormEvent) {
    e.preventDefault();
    if (d.words.trim()) onSave({ ...d, words: d.words.trim(), who: d.who.trim() });
  }
  return (
    <form className="money-inline today-form" onSubmit={submit}>
      <label className="field money-wide">
        <span className="field-label">What</span>
        <input className="input" autoFocus value={d.words} maxLength={400} onChange={(e) => setD({ ...d, words: e.target.value })} />
      </label>
      {!(kindFixed && first.owes === "goal") && (
        <label className="field">
          <span className="field-label">Kind</span>
          <select className="input" value={d.owes} onChange={(e) => setD({ ...d, owes: e.target.value as Draft["owes"] })}>
            <option value="me">I promised</option>
            <option value="them">Promised to me</option>
            {!kindFixed && <option value="goal">A goal</option>}
          </select>
        </label>
      )}
      {d.owes !== "goal" && (
        <label className="field">
          <span className="field-label">{d.owes === "me" ? "To" : "By"}</span>
          <input className="input" value={d.who} maxLength={120} onChange={(e) => setD({ ...d, who: e.target.value })} />
        </label>
      )}
      <label className="field">
        <span className="field-label">Due</span>
        <input className="input" type="date" value={d.due} onChange={(e) => setD({ ...d, due: e.target.value })} />
      </label>
      <button type="submit" className="button button-primary" disabled={busy || !d.words.trim()}>
        {save}
      </button>
      <button type="button" className="button" onClick={onCancel}>
        Cancel
      </button>
    </form>
  );
}

function StateRow({ s, today, busy, change }: { s: StateItem; today: string; busy: boolean; change: (id: string, c: Parameters<typeof changeState>[1]) => Promise<boolean> }) {
  const [editing, setEditing] = useState(false);
  const open = s.status === "open";
  const late = open && !!s.due && daysUntil(s.due, today) < 0;
  return (
    <li className="today-line">
      <span className="today-line-words">
        <span className="today-line-name">{s.words}</span>
        <span className={late ? "money-line-under is-over" : "money-line-under"}>{underWords(s, today)}</span>
        {s.chat_id && (
          <Link className="today-link" to={`/chats/${s.chat_id}`}>
            The chat
          </Link>
        )}
      </span>
      {editing ? (
        <Form
          kindFixed
          first={{ words: s.words, who: s.who ?? "", owes: s.kind === "goal" ? "goal" : (s.owes ?? "me"), due: s.due ?? "" }}
          save="Save"
          busy={busy}
          onCancel={() => setEditing(false)}
          onSave={async (d) => {
            const c = d.owes === "goal" ? { words: d.words, due: d.due } : { words: d.words, who: d.who, owes: d.owes, due: d.due };
            if (await change(s.id, c)) setEditing(false);
          }}
        />
      ) : (
        <span className="today-buttons">
          {!open ? (
            <>
              <span className="money-line-under">{s.status === "done" ? "Done" : "Dropped"}</span>
              <button type="button" className="button" disabled={busy} onClick={() => void change(s.id, { status: "open" })}>
                Open again
              </button>
            </>
          ) : s.confirmed ? (
            <button type="button" className="button" disabled={busy} onClick={() => void change(s.id, { status: "done" })}>
              Done
            </button>
          ) : (
            <button type="button" className="button" disabled={busy} onClick={() => void change(s.id, { confirmed: true })}>
              Yes
            </button>
          )}
          {open && (
            <>
              <button type="button" className="button" disabled={busy} onClick={() => void change(s.id, { status: "dropped" })}>
                {s.confirmed ? "Drop" : "No"}
              </button>
              <button type="button" className="button" disabled={busy} onClick={() => setEditing(true)}>
                Change
              </button>
            </>
          )}
        </span>
      )}
    </li>
  );
}

export function StatePage({ onSignedOut }: Out) {
  const [list, setList] = useState<StateList>();
  const [stopped, setStopped] = useState<Stopped[]>([]);
  const [adding, setAdding] = useState(false);
  const { busy, error, act, failed } = useAct(onSignedOut);

  const load = useCallback(async () => {
    const [got, off] = await Promise.all([getState(), getStopped()]);
    setList(got);
    setStopped(off);
  }, []);
  useEffect(() => {
    load().catch((e) => failed(e, "Your list could not be read."));
  }, [load, failed]);

  const change = (id: string, c: Parameters<typeof changeState>[1]) =>
    act(async () => {
      await changeState(id, c);
      await load();
    }, "That could not be saved.");

  if (!list) {
    return <div className="money">{error ? <p className="set-error" role="alert">{error}</p> : <p className="quiet" role="status">Reading your list…</p>}</div>;
  }
  return (
    <div className="money">
      <Tabs />
      <header className="money-head">
        <h1 className="today-day">Goals and promises</h1>
        {!adding && (
          <button type="button" className="button button-primary" onClick={() => setAdding(true)}>
            Add
          </button>
        )}
      </header>
      <Brief
        title="Goals and promises"
        short="What Keystone thinks you're doing."
        more={["Keystone notes goals and promises you mention in chats, and asks before it counts on them.", "What is due comes up in your morning brief.", "One you drop is not brought up again.", "Settings, Morning brief and notices turns the listening off."]}
      />
      {adding && (
        <div className="set-card">
          <Form
            first={{ words: "", who: "", owes: "me", due: "" }}
            save="Add"
            busy={busy}
            onCancel={() => setAdding(false)}
            onSave={async (d) => {
              const ok = await act(async () => {
                await addState(d.owes === "goal" ? { kind: "goal", words: d.words, due: d.due } : { kind: "promise", words: d.words, who: d.who, owes: d.owes, due: d.due });
                await load();
              }, "That could not be added.");
              if (ok) setAdding(false);
            }}
          />
        </div>
      )}
      {error && (
        <p className="set-error" role="alert">
          {error}
        </p>
      )}
      {list.open.length === 0 && !adding && <div className="set-card set-empty">Nothing yet.</div>}
      {stateGroups(list.open).map((g) => (
        <section key={g.name} className="today-part">
          <h2 className="set-subheading">{g.name}</h2>
          <ul className="set-card money-list">
            {g.items.map((s) => (
              <StateRow key={s.id} s={s} today={list.today} busy={busy} change={change} />
            ))}
          </ul>
        </section>
      ))}
      {stopped.length > 0 && (
        <section className="today-part">
          <h2 className="set-subheading">Not in your brief</h2>
          <ul className="set-card money-list">
            {stopped.map((x) => (
              <li key={x.kind + x.ref} className="today-line">
                <span className="today-line-words">
                  <span className="today-line-name">{x.line}</span>
                  {x.by_itself && <span className="money-line-under">You dismissed it each time</span>}
                </span>
                <span className="today-buttons">
                  <button
                    type="button"
                    className="button"
                    disabled={busy}
                    onClick={() =>
                      void act(async () => {
                        await letBack(x);
                        await load();
                      }, "That could not be saved.")
                    }
                  >
                    Bring back
                  </button>
                </span>
              </li>
            ))}
          </ul>
        </section>
      )}
      {list.closed.length > 0 && (
        <details>
          <summary className="today-closed">Done and dropped ({list.closed.length})</summary>
          <ul className="set-card money-list">
            {list.closed.map((s) => (
              <StateRow key={s.id} s={s} today={list.today} busy={busy} change={change} />
            ))}
          </ul>
        </details>
      )}
    </div>
  );
}

/** The next event and what is due, on the new chat screen. Nothing is drawn when there is neither. */
export function TodayCard() {
  const [t, setT] = useState<Got>();
  const hidden = useViews()?.views.find((v) => v.id === "brief")?.hidden === true;
  useEffect(() => {
    let live = true;
    getBrief().then(
      (got) => live && setT(got),
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, []);
  const now = new Date();
  const words = t?.brief && cardWords(t.brief.items, `${String(now.getHours()).padStart(2, "0")}:${String(now.getMinutes()).padStart(2, "0")}`);
  if (hidden || !words) return null;
  return (
    <Link to="/brief" className="money-card">
      <Icon name="today" />
      <span className="money-card-words">
        <span className="money-card-main">{words.main}</span>
        {words.under && <span className="money-line-under">{words.under}</span>}
      </span>
    </Link>
  );
}
