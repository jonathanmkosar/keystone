// The Memory screens (P6-07, P6-09). The list shows what the person's
// knowledge store keeps as groups of pages, each with its opening line and
// when it last changed: You, Topics, Areas, People, then every other space.
// A page opens whole, to be changed or removed. What the memory pass kept
// from chats is a row of its group, with Correct and Forget. An export of
// Markdown pages is brought in from here. The look follows the owner's
// reference of December 18, 2026; docs/architecture/memory-screens.md and
// memory-pages.md have the server's side.

import { useCallback, useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import { Link, useNavigate, useParams, useSearchParams } from "react-router";
import { ApiError, listSettings, setSetting } from "./api";
import { useChats } from "./chats";
import { Icon } from "./Icon";
import { Info } from "./Info";
import { Markdown } from "./Markdown";
import { OpenCopy, SaveCopy } from "./MemoryCopy";
import { MemoryWaymarks } from "./MemoryWaymarks";
import {
  changeMemoryPage,
  correctFact,
  factStillTrue,
  forgetFact,
  importMemory,
  isSealedCopy,
  labelMemorySpace,
  memoryOverview,
  newMemoryPage,
  ownWaymarks,
  readMemoryPage,
  removeMemoryPage,
  reviseMemoryPage,
  type MemoryDraft,
  type MemoryOverview,
  type MemoryPageView,
  type MemorySpace,
  type OldFact,
  type Remembered,
} from "./memoryCalls";
import { alsoWords, byTitle, factsOf, groupChoices, groupFrom, groupName, groupShown, hasPages, importWords, inOrder, memorySwitches, revisedWords, storeName, updatedWords, type ImportDone, type SwitchRow } from "./memoryPages";
import { waymarksLink, waymarksTarget } from "./waymarksLink";
import "./memory.css";

type Loaded = { state: "loading" } | { state: "ready"; memory: MemoryOverview } | { state: "failed"; why: string };

function failure(e: unknown, fallback: string): string {
  if (e instanceof ApiError) {
    if (e.kind === "signed-out") return "You are signed out. Sign in, then try again.";
    if (e.said && e.status >= 400 && e.status < 500) {
      const s = e.said.charAt(0).toUpperCase() + e.said.slice(1);
      return /[.!?]$/.test(s) ? s : `${s}.`;
    }
    if (e.kind === "not-ready") return "The server did not answer. Check that it is running.";
  }
  return fallback;
}

function day(when: string): string {
  const d = new Date(when);
  return Number.isNaN(d.getTime()) ? "" : d.toLocaleDateString(undefined, { year: "numeric", month: "short", day: "numeric" });
}

type Editing = { source: string; fact: string; mode: "correct" | "forget" } | null;

/** One fact, with Correct and Forget. */
function Fact({
  m,
  fact,
  editing,
  busy,
  onEdit,
  onCorrect,
  onForget,
  onStillTrue,
}: {
  m: Remembered;
  fact: string;
  editing: Editing;
  busy: boolean;
  onEdit: (e: Editing) => void;
  onCorrect: (text: string) => void;
  onForget: () => void;
  onStillTrue: (old: OldFact) => void;
}) {
  const old = m.old?.find((o) => o.fact === fact);
  const mine = editing !== null && editing.source === m.source_id && editing.fact === fact;
  const [draft, setDraft] = useState(fact);
  useEffect(() => {
    if (mine && editing?.mode === "correct") setDraft(fact);
  }, [mine, editing, fact]);

  if (mine && editing?.mode === "correct") {
    const save = (e: FormEvent) => {
      e.preventDefault();
      if (draft.trim() && draft.trim() !== fact) onCorrect(draft.trim());
    };
    return (
      <li className="mem-fact is-editing">
        <form className="mem-edit" onSubmit={save}>
          <label className="mem-edit-label" htmlFor={`fix-${m.source_id}`}>
            Correct the fact
          </label>
          <textarea id={`fix-${m.source_id}`} className="mem-edit-box" value={draft} rows={2} autoFocus onChange={(e) => setDraft(e.target.value)} />
          <span className="mem-edit-actions">
            <button type="submit" className="button button-primary" disabled={busy || !draft.trim() || draft.trim() === fact}>
              Save
            </button>
            <button type="button" className="button" disabled={busy} onClick={() => onEdit(null)}>
              Cancel
            </button>
          </span>
        </form>
      </li>
    );
  }
  return (
    <li className="mem-fact">
      <span className="mem-fact-text">
        <span className={old ? "mem-fact-old" : undefined}>{fact}</span>
        {old && (
          <span className="mem-fact-now">
            Until {day(`${old.until}T12:00:00`)}.{old.now && ` Now: ${old.now}`}
          </span>
        )}
      </span>
      {mine && editing?.mode === "forget" ? (
        <span className="mem-confirm" role="alert">
          <span>Forget this fact?</span>
          <button type="button" className="button mem-danger" disabled={busy} onClick={onForget}>
            Forget
          </button>
          <button type="button" className="button" disabled={busy} onClick={() => onEdit(null)}>
            Keep
          </button>
        </span>
      ) : (
        <span className="mem-fact-actions">
          {old && (
            <button type="button" className="mem-link" disabled={busy} onClick={() => onStillTrue(old)}>
              <Icon name="retry" size={14} />
              Still true
            </button>
          )}
          <button type="button" className="mem-link" disabled={busy} onClick={() => onEdit({ source: m.source_id, fact, mode: "correct" })}>
            <Icon name="pencil" size={14} />
            Correct
          </button>
          <button type="button" className="mem-link" disabled={busy} onClick={() => onEdit({ source: m.source_id, fact, mode: "forget" })}>
            <Icon name="trash" size={14} />
            Forget
          </button>
        </span>
      )}
    </li>
  );
}

/** The facts the memory pass kept in one space, by the reply they came from. */
function Facts({
  sp,
  editing,
  busy,
  onEdit,
  onCorrect,
  onForget,
  onStillTrue,
}: {
  sp: MemorySpace;
  editing: Editing;
  busy: boolean;
  onEdit: (e: Editing) => void;
  onCorrect: (m: Remembered, fact: string, text: string) => void;
  onForget: (m: Remembered, fact: string) => void;
  onStillTrue: (old: OldFact) => void;
}) {
  return (
    <ul className="mem-sources">
      {sp.memories.map((m) => (
        <li key={m.source_id} className="mem-source">
          <p className="mem-from">
            From{" "}
            {m.brought ? <span>a copy brought in</span> : m.chat_gone ? <span>a chat since deleted</span> : <Link to={`/chats/${m.chat_id}`}>{m.chat_title || "an untitled chat"}</Link>}
            <span className="mem-mono"> · {day(m.added)}</span>
          </p>
          <ul className="mem-facts">
            {m.facts.map((f) => (
              <Fact key={f} m={m} fact={f} editing={editing} busy={busy} onEdit={onEdit} onCorrect={(text) => onCorrect(m, f, text)} onForget={() => onForget(m, f)} onStillTrue={onStillTrue} />
            ))}
          </ul>
        </li>
      ))}
    </ul>
  );
}

/** One row of a group: a title, a line under it, when it changed, and the way in. */
function Row({ to, title, summary, updated }: { to: string; title: string; summary?: string; updated?: string }) {
  return (
    <li>
      <Link className="mem-row" to={to}>
        <span className="mem-row-text">
          <span className="mem-row-title">{title}</span>
          {summary && <span className="mem-row-summary">{summary}</span>}
          {updated && <span className="mem-row-when">{updated}</span>}
        </span>
        <span className="mem-row-go">
          <Icon name="caret" size={18} />
        </span>
      </Link>
    </li>
  );
}

/** One group: a space of the store, as a card of rows. */
function Group({ sp, now, canLabel, onLabelled }: { sp: MemorySpace; now: Date; canLabel: boolean; onLabelled: () => void }) {
  // A sensitive group's rows are shown only when asked for, and the asking
  // is forgotten when the group's label changes: a group just marked
  // sensitive hides its rows, and one marked normal shows them. Held as
  // state from the first label alone, a hidden group marked normal was left
  // with no rows and no Show (found from the iOS app's work, its decision
  // 0018).
  const [revealed, setRevealed] = useState(false);
  const shown = groupShown(sp.sensitive, revealed);
  const setShown = (next: (was: boolean) => boolean) => setRevealed(next(shown));
  // Marking a group normal again is asked about first: it lets its pages
  // reach any model. Marking it sensitive only narrows, and is done at once.
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const { lost } = useChats();
  const facts = factsOf(sp);
  const id = `group-${sp.name}`;

  async function mark(sensitive: boolean) {
    setBusy(true);
    setProblem("");
    try {
      await labelMemorySpace(sp.name, sensitive);
      setRevealed(false);
      setAsking(false);
      onLabelled();
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") lost();
      else setProblem(failure(e, "The group could not be marked. Nothing was changed."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="mem-group" aria-labelledby={id}>
      <header className="mem-group-head">
        <h2 id={id} className="mem-group-name">
          {groupName(sp.name)}
        </h2>
        {sp.sensitive && <span className="mem-badge">Sensitive</span>}
        {sp.sensitive && (
          <button type="button" className="mem-link" onClick={() => setShown((s) => !s)}>
            {shown ? "Hide" : "Show"}
          </button>
        )}
        {canLabel && (
          <button type="button" className="mem-link mem-group-mark" disabled={busy} onClick={() => (sp.sensitive ? setAsking((a) => !a) : void mark(true))}>
            {sp.sensitive ? "Mark normal" : "Mark sensitive"}
          </button>
        )}
      </header>
      {problem && (
        <p className="mem-problem" role="alert">
          {problem}
        </p>
      )}
      {asking && (
        <p className="mem-confirm mem-confirm-page" role="alert">
          <span>Mark {groupName(sp.name)} normal? Its pages may then be given to any model you use, hosted ones included.</span>
          <button type="button" className="button mem-danger" disabled={busy} onClick={() => void mark(false)}>
            Mark normal
          </button>
          <button type="button" className="button" disabled={busy} onClick={() => setAsking(false)}>
            Keep sensitive
          </button>
        </p>
      )}
      {sp.sensitive && !shown && <p className="quiet mem-small mem-group-note">Kept to models marked local or trusted. Hidden until you ask.</p>}
      {shown && (
        <ul className="mem-rows">
          {byTitle(sp.pages).map((p) => (
            <Row key={p.id} to={`/memory/pages/${encodeURIComponent(p.id)}`} title={p.title} summary={p.summary} updated={updatedWords(p.updated, now)} />
          ))}
          {facts.count > 0 && (
            <Row
              to={`/memory/from-chats/${encodeURIComponent(sp.name)}`}
              title="From your chats"
              summary={facts.count === 1 ? "1 fact kept from a reply, to correct or forget" : `${facts.count} facts kept from replies, to correct or forget`}
              updated={updatedWords(facts.newest, now)}
            />
          )}
          {sp.more_pages > 0 && <li className="mem-row-more quiet">and {sp.more_pages === 1 ? "1 more page" : `${sp.more_pages} more pages`}</li>}
        </ul>
      )}
    </section>
  );
}

/** Reads the overview, and says so while it is read or when it cannot be. */
function useOverview(): { loaded: Loaded; load: () => Promise<void> } {
  const { lost } = useChats();
  const [loaded, setLoaded] = useState<Loaded>({ state: "loading" });
  const load = useCallback(async () => {
    try {
      setLoaded({ state: "ready", memory: await memoryOverview() });
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") lost();
      else setLoaded({ state: "failed", why: failure(e, "What is remembered could not be read.") });
    }
  }, [lost]);
  useEffect(() => {
    void load();
  }, [load]);
  return { loaded, load };
}

/** The bar at the top of a screen inside Memory: the way back, a title, and one action. */
function Bar({ back, title, children }: { back: string; title: string; children?: ReactNode }) {
  return (
    <header className="mem-bar">
      <Link className="mem-round" to={back} aria-label="Back">
        <Icon name="back" size={20} />
      </Link>
      <h1 className="mem-bar-title">{title}</h1>
      <span className="mem-bar-end">{children}</span>
    </header>
  );
}

function Waiting({ title, back, words }: { title: string; back: string; words: string }) {
  return (
    <div className="mem" aria-busy="true">
      <div className="mem-col">
        <Bar back={back} title={title} />
        <p className="quiet mem-small">{words}</p>
      </div>
    </div>
  );
}

function Failed({ title, back, why, again }: { title: string; back: string; why: string; again: () => void }) {
  return (
    <div className="mem">
      <div className="mem-col">
        <Bar back={back} title={title} />
        <p className="quiet">{why}</p>
        <p>
          <button type="button" className="button" onClick={again}>
            <Icon name="retry" size={16} />
            Try again
          </button>
        </p>
      </div>
    </div>
  );
}

/** The list: every group of pages, with Import and New page. */
/**
 * How memory works (P6-12): the person's own on-and-off settings for
 * memory, each flipped where it is, and the way to the rest of them. The
 * names and lines are the registry's, so they read as Settings does. When
 * the settings cannot be read the switches are left out, and the way to
 * Settings stays.
 */
function Switches({ onSignedOut }: { onSignedOut: () => void }) {
  const [rows, setRows] = useState<SwitchRow[]>([]);
  const [busy, setBusy] = useState("");
  const [problem, setProblem] = useState("");

  useEffect(() => {
    let gone = false;
    listSettings()
      .then((d) => {
        if (!gone) setRows(memorySwitches(d.settings));
      })
      .catch((e: unknown) => {
        if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      });
    return () => {
      gone = true;
    };
  }, [onSignedOut]);

  async function flip(row: SwitchRow) {
    setBusy(row.key);
    setProblem("");
    try {
      const now = await setSetting(row.key, row.on ? "false" : "true");
      setRows((all) => all.map((r) => (r.key === row.key ? { ...r, on: now.value === "true" } : r)));
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setProblem(failure(e, `${row.title} could not be changed. It is as it was.`));
    } finally {
      setBusy("");
    }
  }

  return (
    <section className="mem-group" aria-labelledby="group-how">
      <header className="mem-group-head">
        <h2 id="group-how" className="mem-group-name">
          How memory works
        </h2>
      </header>
      {problem && (
        <p className="mem-problem" role="alert">
          {problem}
        </p>
      )}
      <ul className="mem-rows">
        {rows.map((row) => (
          <li key={row.key} className="mem-row mem-switch-row">
            <span className="mem-row-text">
              <span className="mem-row-title" id={`switch-${row.key}`}>
                {row.title}
              </span>
              <span className="mem-row-summary">{row.summary}</span>
            </span>
            <button
              type="button"
              role="switch"
              aria-checked={row.on}
              aria-labelledby={`switch-${row.key}`}
              className={row.on ? "mem-switch is-on" : "mem-switch"}
              disabled={busy !== ""}
              onClick={() => void flip(row)}
            >
              <span className="mem-switch-knob" />
            </button>
          </li>
        ))}
        <Row to="/settings/memory" title="More memory settings" summary="What is recalled and how much, where what is remembered is kept, and the knowledge store itself." />
      </ul>
    </section>
  );
}

export function Memory() {
  const { lost } = useChats();
  const { loaded, load } = useOverview();
  const [busy, setBusy] = useState(false);
  const [said, setSaid] = useState<{ text: string; problem: boolean; skipped?: { file: string; why: string }[] } | null>(null);
  const [params, setParams] = useSearchParams();
  const pick = useRef<HTMLInputElement>(null);
  const [saving, setSaving] = useState(false);
  const [sealed, setSealed] = useState<File | null>(null);
  const now = new Date();
  const [waymarks, setWaymarks] = useState("");

  // Where Waymarks' own pages open, while the memory is in Waymarks.
  const inWaymarks = loaded.state === "ready" && loaded.memory.store.adapter === "waymarks";
  useEffect(() => {
    if (!inWaymarks) return;
    let live = true;
    Promise.all([listSettings(), ownWaymarks().catch(() => "")]).then(
      ([r, inside]) => live && setWaymarks(waymarksLink(r.settings, inside)),
      () => {}, // no settings: no link
    );
    return () => {
      live = false;
    };
  }, [inWaymarks]);

  // A page that was just removed says so once, here.
  useEffect(() => {
    if (params.get("removed") === null) return;
    setSaid({ text: "Removed. The page is gone from your knowledge store.", problem: false });
    setParams({}, { replace: true });
  }, [params, setParams]);

  const failed = (e: unknown, words: string) => {
    if (e instanceof ApiError && e.kind === "signed-out") lost();
    else setSaid({ text: failure(e, words), problem: true });
  };

  async function broughtIn(done: ImportDone) {
    setSealed(null);
    setSaid({ text: importWords(done), problem: false, skipped: done.skipped });
    await load();
  }

  async function bringIn(file: File) {
    setSaid(null);
    setSaving(false);
    setSealed(null);
    setBusy(true);
    try {
      if (await isSealedCopy(file)) setSealed(file);
      else await broughtIn(await importMemory(file));
    } catch (e) {
      failed(e, "The export could not be brought in. Nothing was changed.");
    } finally {
      setBusy(false);
      if (pick.current) pick.current.value = "";
    }
  }

  // A person with no knowledge store is given Keystone's own: their
  // knowledge.adapter setting, which Settings also shows.
  async function turnOn() {
    setBusy(true);
    setSaid(null);
    try {
      await setSetting("knowledge.adapter", "built-in");
      await load();
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") lost();
      else setSaid({ text: failure(e, "Memory could not be turned on. Nothing was changed."), problem: true });
    } finally {
      setBusy(false);
    }
  }

  if (loaded.state === "loading") {
    return (
      <div className="mem" aria-busy="true">
        <div className="mem-col">
          <h1 className="page-title">Memory</h1>
          <p className="quiet mem-small">Reading what is remembered.</p>
        </div>
      </div>
    );
  }
  if (loaded.state === "failed") {
    return (
      <div className="mem">
        <div className="mem-col">
          <h1 className="page-title">Memory</h1>
          <p className="quiet">{loaded.why}</p>
          <p>
            <button type="button" className="button" onClick={() => void load()}>
              <Icon name="retry" size={16} />
              Try again
            </button>
          </p>
        </div>
      </div>
    );
  }

  const m = loaded.memory;
  const groups = inOrder(m.spaces).filter((sp) => sp.pages.length > 0 || sp.memories.length > 0 || sp.more_pages > 0);
  return (
    <div className="mem">
      <div className="mem-col">
        <header className="mem-top">
          <h1 className="page-title">Memory</h1>
          {waymarks && (
            <span className="mem-top-actions">
              <a className="button" href={waymarks} {...waymarksTarget(waymarks)}>
                <Icon name="open" size={16} />
                Open Waymarks
              </a>
            </span>
          )}
          {m.store.adapter !== "none" && (
            <span className="mem-top-actions">
              <input
                ref={pick}
                type="file"
                accept=".zip,.ksmem,application/zip,application/octet-stream"
                className="mem-file"
                aria-label="A copy of a memory, or an export of Markdown pages"
                onChange={(e) => {
                  const file = e.target.files?.[0];
                  if (file) void bringIn(file);
                }}
              />
              {(m.store.can_write_pages || m.store.can_add) && (
                <button type="button" className="button" disabled={busy} onClick={() => pick.current?.click()}>
                  <Icon name="download" size={16} />
                  {busy ? "Bringing in" : "Import"}
                </button>
              )}
              {(groups.length > 0 || m.profile !== "") && (
                <button
                  type="button"
                  className="button"
                  aria-expanded={saving}
                  onClick={() => {
                    setSealed(null);
                    setSaid(null);
                    setSaving(!saving);
                  }}
                >
                  <Icon name="archive" size={16} />
                  Export
                </button>
              )}
              {m.store.can_write_pages && (
                <Link className="button button-primary" to="/memory/new">
                  <Icon name="plus" size={16} />
                  New page
                </Link>
              )}
            </span>
          )}
        </header>
        {saving && <SaveCopy pages={hasPages(m.spaces)} onSaid={(text) => setSaid({ text, problem: false })} onFailed={failed} onClose={() => setSaving(false)} />}
        {sealed && <OpenCopy file={sealed} onDone={(d) => void broughtIn(d)} onFailed={failed} onClose={() => setSealed(null)} />}
        {m.store.adapter !== "none" && (
          <p className="quiet mem-store">
            {storeName(m.store.adapter)}. What is kept here is found again in your chats. <Info title="Your memory" points={[m.store.can_write_pages ? "Open a page to change or remove it." : m.store.note]} />
          </p>
        )}
        {alsoWords(m.store.also) && <p className="quiet mem-store">{alsoWords(m.store.also)}</p>}
        {m.store.unavailable && (
          <p className="mem-problem" role="alert">
            {m.store.unavailable}
          </p>
        )}
        {said && (
          <div className={said.problem ? "mem-problem" : "mem-said"} role={said.problem ? "alert" : "status"}>
            <p>{said.text}</p>
            {said.skipped && said.skipped.length > 0 && (
              <ul className="mem-skipped">
                {said.skipped.map((s) => (
                  <li key={s.file}>
                    <span className="mem-mono">{s.file}</span>: {s.why}
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
        {m.store.adapter === "none" && (
          <div className="mem-on">
            <p>
              Keystone keeps no memory for you yet. Turned on, it keeps pages in a store of its own on this machine, finds them again in your chats, and takes in what
              another assistant exported.
            </p>
            <button type="button" className="button button-primary" disabled={busy} onClick={() => void turnOn()}>
              <Icon name="plus" size={16} />
              {busy ? "Turning on" : "Turn on memory"}
            </button>
          </div>
        )}
        {groups.length === 0 && m.store.adapter !== "none" && (
          <p className="quiet mem-small mem-empty">
            Nothing is kept here yet.{" "}
            {m.store.can_write_pages
              ? "Bring in the memory another assistant exported with Import, or write a page of your own. After each reply, the memory pass also keeps the lasting facts it finds, unless the chat is incognito."
              : "After each reply, the memory pass keeps the lasting facts it finds, unless the chat is incognito."}
          </p>
        )}
        {groups.map((sp) => (
          <Group key={sp.name} sp={sp} now={now} canLabel={m.store.can_label === true} onLabelled={() => void load()} />
        ))}
        {m.more > 0 && <p className="quiet mem-small">{m.more === 1 ? "1 older source is" : `${m.more} older sources are`} not listed.</p>}

        <MemoryWaymarks adapter={m.store.adapter} onChanged={() => void load()} onSignedOut={lost} />

        <Switches onSignedOut={lost} />

        <section className="mem-group" aria-labelledby="group-every-chat">
          <header className="mem-group-head">
            <h2 id="group-every-chat" className="mem-group-name">
              Every chat starts with
            </h2>
          </header>
          <ul className="mem-rows">
            <Row to="/settings/profile" title="Profile" summary={m.profile ? m.profile.replace(/\s+/g, " ") : "You have written no profile. It starts every chat, with every model."} />
            <li>
              <details className="mem-map-fold">
                <summary className="mem-row">
                  <span className="mem-row-text">
                    <span className="mem-row-title">Map of your store</span>
                    <span className="mem-row-summary">Built from the pages above and rebuilt when they change. A model that may not read sensitive content gets it without the sensitive groups.</span>
                  </span>
                  <span className="mem-row-go">
                    <Icon name="chevron" size={18} />
                  </span>
                </summary>
                {m.map ? <pre className="mem-map">{m.map}</pre> : <p className="quiet mem-small mem-group-note">There is no map: the store holds no pages yet.</p>}
              </details>
            </li>
          </ul>
        </section>
      </div>
    </div>
  );
}

/** The fields of a page: a title, the line that says what it is, and its words. */
function PageForm({
  first,
  busy,
  save,
  onSave,
  onCancel,
  children,
}: {
  first: MemoryDraft;
  busy: boolean;
  save: string;
  onSave: (d: MemoryDraft) => void;
  onCancel: () => void;
  children?: ReactNode;
}) {
  const [draft, setDraft] = useState<MemoryDraft>(first);
  const ready = draft.title.trim() !== "" && (draft.summary.trim() !== "" || draft.body.trim() !== "");
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (ready) onSave({ title: draft.title.trim(), summary: draft.summary.trim(), body: draft.body.trim() });
  };
  return (
    <form className="mem-form" onSubmit={submit}>
      {children}
      <label className="mem-field">
        <span className="mem-field-name">Title</span>
        <input className="mem-input" value={draft.title} onChange={(e) => setDraft({ ...draft, title: e.target.value })} autoComplete="off" />
      </label>
      <label className="mem-field">
        <span className="mem-field-name">What it is, in a line</span>
        <input className="mem-input" value={draft.summary} onChange={(e) => setDraft({ ...draft, summary: e.target.value })} autoComplete="off" />
      </label>
      <label className="mem-field">
        <span className="mem-field-name">What to remember</span>
        <textarea className="mem-input mem-words" rows={10} value={draft.body} onChange={(e) => setDraft({ ...draft, body: e.target.value })} placeholder={"- One thing to a line"} />
      </label>
      <span className="mem-edit-actions">
        <button type="submit" className="button button-primary" disabled={busy || !ready}>
          {save}
        </button>
        <button type="button" className="button" disabled={busy} onClick={onCancel}>
          Cancel
        </button>
      </span>
    </form>
  );
}

type PageLoaded = { state: "loading" } | { state: "ready"; page: MemoryPageView } | { state: "failed"; why: string };

/** One page, whole: read, changed or removed. */
export function MemoryPageScreen() {
  const { id = "" } = useParams();
  const { lost } = useChats();
  const go = useNavigate();
  const [loaded, setLoaded] = useState<PageLoaded>({ state: "loading" });
  const [mode, setMode] = useState<"read" | "edit" | "remove">("read");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const [ask, setAsk] = useState("");
  const [telling, setTelling] = useState(false);
  // The page as it was before Keystone last wrote it again, with what was
  // altered: kept only while this screen is open, so it can be put back.
  const [before, setBefore] = useState<{ draft: MemoryDraft; words: string } | null>(null);
  const [said, setSaid] = useState("");

  const load = useCallback(async () => {
    setLoaded({ state: "loading" });
    try {
      setLoaded({ state: "ready", page: await readMemoryPage(id) });
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") lost();
      else setLoaded({ state: "failed", why: e instanceof ApiError && e.status === 404 ? "There is no such page. It may have been removed." : failure(e, "The page could not be read.") });
    }
  }, [id, lost]);
  useEffect(() => {
    void load();
  }, [load]);

  if (loaded.state === "loading") return <Waiting title="Memory" back="/memory" words="Reading the page." />;
  if (loaded.state === "failed") return <Failed title="Memory" back="/memory" why={loaded.why} again={() => void load()} />;
  const page = loaded.page;

  async function save(d: MemoryDraft) {
    setBusy(true);
    setProblem("");
    try {
      setLoaded({ state: "ready", page: await changeMemoryPage(page.id, d) });
      setBefore(null);
      setSaid("");
      setMode("read");
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") lost();
      else setProblem(failure(e, "The page could not be changed. Nothing was changed."));
    } finally {
      setBusy(false);
    }
  }

  // Telling Keystone what to change: a model writes the page again, and
  // the page shown is what was kept.
  async function tell(e: FormEvent) {
    e.preventDefault();
    const words = ask.trim();
    if (!words || busy) return;
    setBusy(true);
    setTelling(true);
    setProblem("");
    try {
      const was = { title: page.title, summary: page.summary, body: page.body };
      const now = await reviseMemoryPage(page.id, words);
      const altered = revisedWords(was, now);
      setLoaded({ state: "ready", page: now });
      setBefore(altered ? { draft: was, words: altered } : null);
      setSaid(altered ? "" : "The page was kept as it was.");
      setAsk("");
    } catch (err) {
      if (err instanceof ApiError && err.kind === "signed-out") lost();
      else setProblem(failure(err, "The page could not be changed. It is as it was."));
    } finally {
      setBusy(false);
      setTelling(false);
    }
  }

  // Putting it back keeps the page as it was before the rewrite, as any
  // change by hand is kept.
  async function putBack() {
    if (!before || busy) return;
    setBusy(true);
    setProblem("");
    try {
      setLoaded({ state: "ready", page: await changeMemoryPage(page.id, before.draft) });
      setBefore(null);
      setSaid("Put back as it was.");
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") lost();
      else setProblem(failure(e, "The page could not be put back. It is as Keystone wrote it."));
    } finally {
      setBusy(false);
    }
  }

  async function remove() {
    setBusy(true);
    setProblem("");
    try {
      await removeMemoryPage(page.id);
      go("/memory?removed", { replace: true });
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") lost();
      else setProblem(failure(e, "The page could not be removed. Nothing was changed."));
      setBusy(false);
    }
  }

  const when = updatedWords(page.updated, new Date());
  return (
    <div className="mem mem-tall">
      <div className="mem-col">
        <Bar back="/memory" title={page.title}>
          {page.can_change && (
            <button type="button" className="mem-round mem-round-danger" aria-label="Remove this page" disabled={busy} onClick={() => setMode(mode === "remove" ? "read" : "remove")}>
              <Icon name="trash" size={20} />
            </button>
          )}
        </Bar>
        {problem && (
          <p className="mem-problem" role="alert">
            {problem}
          </p>
        )}
        {mode === "read" && before && (
          <p className="mem-said mem-back" role="status">
            <span>{before.words}</span>
            <button type="button" className="mem-link" disabled={busy} onClick={() => void putBack()}>
              Put it back
            </button>
          </p>
        )}
        {mode === "read" && !before && said && (
          <p className="mem-said" role="status">
            {said}
          </p>
        )}
        {mode === "remove" && (
          <p className="mem-confirm mem-confirm-page" role="alert">
            <span>Remove this page? It is taken out of your knowledge store for good.</span>
            <button type="button" className="button mem-danger" disabled={busy} onClick={() => void remove()}>
              Remove
            </button>
            <button type="button" className="button" disabled={busy} onClick={() => setMode("read")}>
              Keep
            </button>
          </p>
        )}
        {mode === "edit" ? (
          <PageForm first={{ title: page.title, summary: page.summary, body: page.body }} busy={busy} save="Save" onSave={(d) => void save(d)} onCancel={() => setMode("read")} />
        ) : (
          <article className="mem-page">
            {page.summary && <p className="mem-page-summary">{page.summary}</p>}
            <p className="mem-page-when">
              {[groupName(page.space), when, page.sensitive ? "Sensitive: kept to models marked local or trusted" : ""].filter(Boolean).join(" · ")}
            </p>
            {page.body ? <Markdown text={page.body} /> : <p className="quiet mem-small">The page has no more words than its opening line.</p>}
            {page.sources > 0 && <p className="quiet mem-small">{page.sources === 1 ? "It cites 1 source of your store." : `It cites ${page.sources} sources of your store.`}</p>}
            {page.can_change ? (
              <p>
                <button type="button" className="button" disabled={busy} onClick={() => setMode("edit")}>
                  <Icon name="pencil" size={16} />
                  Change this page
                </button>
              </p>
            ) : (
              <p className="quiet mem-small">Pages are written in the store itself. To change one, change it there.</p>
            )}
          </article>
        )}
        {mode === "read" && page.can_change && (
          <form className="mem-tell" onSubmit={(e) => void tell(e)}>
            <textarea
              className="mem-tell-input"
              rows={1}
              value={ask}
              placeholder="Tell Keystone what to change"
              aria-label="Tell Keystone what to change in this page"
              disabled={busy}
              onChange={(e) => setAsk(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter" && !e.shiftKey) void tell(e);
              }}
            />
            <button type="submit" className="mem-round mem-tell-send" aria-label="Change the page" disabled={busy || !ask.trim()}>
              <Icon name="send" size={18} />
            </button>
            {telling && (
              <p className="quiet mem-small mem-tell-wait" role="status">
                A model on your own machines is writing the page again.
              </p>
            )}
          </form>
        )}
      </div>
    </div>
  );
}

/** A new page of the person's own. */
export function MemoryNewPage() {
  const { lost } = useChats();
  const go = useNavigate();
  const { loaded, load } = useOverview();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const [group, setGroup] = useState("topics");
  const [other, setOther] = useState("");

  if (loaded.state === "loading") return <Waiting title="New page" back="/memory" words="Reading your groups." />;
  if (loaded.state === "failed") return <Failed title="New page" back="/memory" why={loaded.why} again={() => void load()} />;
  if (!loaded.memory.store.can_write_pages) {
    return (
      <div className="mem">
        <div className="mem-col">
          <Bar back="/memory" title="New page" />
          <p className="quiet">{loaded.memory.store.adapter === "none" ? loaded.memory.store.note : "Your knowledge store writes its own pages and takes none from here."}</p>
        </div>
      </div>
    );
  }

  async function save(d: MemoryDraft) {
    const space = group === "" ? groupFrom(other) : group;
    if (space === "") {
      setProblem("Name the group the page goes in.");
      return;
    }
    setBusy(true);
    setProblem("");
    try {
      const made = await newMemoryPage(space, d);
      go(`/memory/pages/${encodeURIComponent(made.id)}`, { replace: true });
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") lost();
      else setProblem(failure(e, "The page could not be written."));
      setBusy(false);
    }
  }

  return (
    <div className="mem">
      <div className="mem-col">
        <Bar back="/memory" title="New page" />
        {problem && (
          <p className="mem-problem" role="alert">
            {problem}
          </p>
        )}
        <PageForm first={{ title: "", summary: "", body: "" }} busy={busy} save="Save page" onSave={(d) => void save(d)} onCancel={() => go("/memory")}>
          <label className="mem-field">
            <span className="mem-field-name">Group</span>
            <select className="mem-input" value={group} onChange={(e) => setGroup(e.target.value)}>
              {groupChoices(loaded.memory.spaces).map((g) => (
                <option key={g} value={g}>
                  {groupName(g)}
                </option>
              ))}
              <option value="">A new group</option>
            </select>
          </label>
          {group === "" && (
            <label className="mem-field">
              <span className="mem-field-name">The new group's name</span>
              <input className="mem-input" value={other} onChange={(e) => setOther(e.target.value)} autoComplete="off" />
            </label>
          )}
        </PageForm>
      </div>
    </div>
  );
}

/** What the memory pass kept from chats in one group, to correct or forget. */
export function MemoryFromChats() {
  const { space = "" } = useParams();
  const { lost } = useChats();
  const { loaded, load } = useOverview();
  const [editing, setEditing] = useState<Editing>(null);
  const [busy, setBusy] = useState(false);
  const [said, setSaid] = useState<{ text: string; problem: boolean } | null>(null);
  const title = `${groupName(space)}: from your chats`;

  async function change(work: () => Promise<{ note: string }>) {
    setBusy(true);
    setSaid(null);
    try {
      const done = await work();
      setSaid({ text: done.note, problem: false });
      setEditing(null);
      await load();
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") lost();
      else setSaid({ text: failure(e, "The change could not be made. Nothing was changed."), problem: true });
      if (e instanceof ApiError && e.status === 404) await load();
    } finally {
      setBusy(false);
    }
  }

  if (loaded.state === "loading") return <Waiting title={title} back="/memory" words="Reading what is remembered." />;
  if (loaded.state === "failed") return <Failed title={title} back="/memory" why={loaded.why} again={() => void load()} />;
  const sp = loaded.memory.spaces.find((s) => s.name === space);
  return (
    <div className="mem">
      <div className="mem-col">
        <Bar back="/memory" title={title} />
        <p className="quiet mem-store">
          What was kept from your chats. <Info title="Forgetting a fact" points={[loaded.memory.store.note]} />
        </p>
        {said && (
          <p className={said.problem ? "mem-problem" : "mem-said"} role={said.problem ? "alert" : "status"}>
            {said.text}
          </p>
        )}
        {sp && sp.memories.length > 0 ? (
          <Facts
            sp={sp}
            editing={editing}
            busy={busy}
            onEdit={(e) => {
              setEditing(e);
              setSaid(null);
            }}
            onCorrect={(mem, fact, text) => void change(() => correctFact(mem.source_id, fact, text))}
            onForget={(mem, fact) => void change(() => forgetFact(mem.source_id, fact))}
            onStillTrue={(old) => void change(async () => (await factStillTrue(old.id), { note: "It counts as true again." }))}
          />
        ) : (
          <p className="quiet mem-small">The memory pass has kept nothing here.</p>
        )}
      </div>
    </div>
  );
}
