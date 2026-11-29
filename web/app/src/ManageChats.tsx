// The Recents screen (P4-06, made Recents in P10-14 after the owner's
// screenshots of November 29, 2026): every chat as a list of rows, each its
// kind's icon, its title, "New · 14 minutes ago" and a dot, with keyword
// search, filters, sorting, and select, archive and delete. A … button in
// its head chooses Select chats and a view: All, Pinned or Archived. The
// server does the searching, the sorting and the deleting
// (docs/architecture/manage-chats.md); this file draws what it answers.
// Provisional: no mockup draws it.
//
// On a phone: no box takes the focus by itself, since that raises the
// keyboard and halves the page; the text box is 16px, so the browser does
// not zoom in on it; the filters and the sort are behind the … menu; and the
// confirmation is placed in the part of the screen that can be seen, which
// the keyboard moves and CSS cannot tell.

import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from "react";
import { Link, useLocation, useSearchParams } from "react-router";
import { ApiError } from "./api";
import { useChats } from "./chats";
import { Icon } from "./Icon";
import { importedFacts } from "./Imported";
import { chatTable, deleteChats, matchingIds, type Filter, type Order, type Part, type Skipped, type Sort, type TableAsk, type TableRow } from "./manageCalls";
import { useNarrow } from "./PhoneSheet";
import { Glyph, KindIcon, MoreButton, noArchiveYet, RowDot, RowMenu, setChatArchived, useRowMenu } from "./RowMenu";
import { useSeenChats } from "./seen";
import { isUnread, kindOf, rowLine, viewFilters, viewOf, views, viewWords, type View } from "./sideMenuRules";
import "./manage-chats.css";

/** How long the box waits after the last key before it asks the server. */
const typingPause = 250;

// Pinned is a view of its own now, chosen in the … menu, so it is not a chip.
const filterNames: { key: Filter; label: string; title: string }[] = [
  { key: "imported", label: "Imported", title: "Chats brought in from another app" },
  { key: "project", label: "In a project", title: "Chats that are in a project" },
  { key: "task", label: "Tasks", title: "The chats background tasks and scheduled runs worked in" },
  { key: "subagent", label: "Sub-agents", title: "The chats sub-agents worked in" },
];

const sortNames: { key: Sort; label: string }[] = [
  { key: "active", label: "Last activity" },
  { key: "title", label: "Title" },
  { key: "messages", label: "Size" },
  { key: "match", label: "Best match" },
];

/** The order a sort starts in when it is picked: newest, A to Z, largest, best. */
function firstOrder(sort: Sort): Order {
  return sort === "title" || sort === "match" ? "asc" : "desc";
}

function count(n: number, one: string, many: string): string {
  return n === 1 ? `1 ${one}` : `${n.toLocaleString()} ${many}`;
}

function Parts({ parts }: { parts: Part[] }) {
  return (
    <>
      {parts.map((p, i) =>
        p.match ? (
          <mark key={i} className="manage-hit">
            {p.text}
          </mark>
        ) : (
          <span key={i}>{p.text}</span>
        ),
      )}
    </>
  );
}

/** The small marks a chat wears on a wide screen. Its kind and its dot say the rest. */
function Marks({ row }: { row: TableRow }) {
  const marks: ReactNode[] = [];
  if (row.imported) {
    marks.push(
      <span key="imported" className="manage-mark" title={`Imported from ${row.imported.from}. ${importedFacts(row.imported)}`}>
        imported
      </span>,
    );
  }
  if (row.held) {
    marks.push(
      <span key="held" className="manage-mark is-held" title="It was sent content from a sensitive space, so only a local or trusted model answers in it">
        sensitive
      </span>,
    );
  }
  if (row.shared) {
    marks.push(
      <span key="shared" className="manage-mark" title={`${count(row.shared, "share link is", "share links are")} open. Deleting the chat turns ${row.shared === 1 ? "it" : "them"} off.`}>
        <Icon name="link" size={12} />
        shared
      </span>,
    );
  }
  if (row.incognito) {
    marks.push(
      <span key="incognito" className="manage-mark" title="An incognito chat: nothing is remembered from it">
        incognito
      </span>,
    );
  }
  if (marks.length === 0) return null;
  return <span className="manage-marks">{marks}</span>;
}

/** What the search found in a chat, under its title. */
function Line({ row }: { row: TableRow }) {
  const m = row.match;
  if (!m?.snippet || m.snippet.length === 0) return null;
  return (
    <span className="manage-line">
      <span className="manage-who">{m.role === "user" ? "You: " : "Reply: "}</span>
      <Parts parts={m.snippet} />
      {m.messages > 1 && <span className="manage-more-hits"> (and {count(m.messages - 1, "more message", "more messages")})</span>}
    </span>
  );
}

function RecentRow({
  row,
  picked,
  selecting,
  unread,
  archived,
  busy,
  onPick,
  onChanged,
  onUnarchive,
  onDelete,
}: {
  row: TableRow;
  picked: boolean;
  selecting: boolean;
  unread: boolean;
  archived: boolean;
  busy: boolean;
  onPick: (id: string, on: boolean) => void;
  onChanged: () => void;
  onUnarchive: (id: string) => void;
  onDelete: (id: string) => void;
}) {
  const menu = useRowMenu();
  const title = row.title || "New chat";
  const kind = kindOf(row);
  const m = row.match;
  const line = rowLine(row.active, unread);
  return (
    <div className={["recents-row", picked ? "is-picked" : "", menu.open ? "is-menu" : ""].filter(Boolean).join(" ")} role="listitem">
      {selecting && (
        <label className="manage-check">
          <input type="checkbox" checked={picked} aria-label={`Select ${title}`} onChange={(e) => onPick(row.id, e.target.checked)} />
        </label>
      )}
      <Link to={`/chats/${row.id}`} className="recents-open" {...menu.press}>
        <KindIcon kind={kind} size={18} />
        <span className="recents-text">
          <span className="manage-title-line">
            {row.starred && (
              <span className="pin-mark" title="Pinned">
                <Icon name="pin" size={14} />
              </span>
            )}
            <span className={row.title ? "manage-title" : "manage-title nav-untitled"}>{m?.title && m.title_parts ? <Parts parts={m.title_parts} /> : title}</span>
          </span>
          <span className={unread ? "recents-when is-new" : "recents-when"}>
            {line}
            {row.project && <span className="recents-project"> · {row.project.name}</span>}
          </span>
          <Line row={row} />
          <Marks row={row} />
        </span>
        <RowDot busy={row.busy || row.working} unread={unread} />
      </Link>
      {archived && !selecting && (
        <span className="recents-actions">
          <button type="button" className="button" disabled={busy} onClick={() => onUnarchive(row.id)}>
            <Glyph name="archive" size={16} />
            Unarchive
          </button>
          <button type="button" className="button manage-danger" disabled={busy} onClick={() => onDelete(row.id)}>
            <Icon name="trash" size={16} />
            Delete
          </button>
        </span>
      )}
      {!selecting && <MoreButton title={title} open={menu.open} onOpen={menu.show} />}
      {menu.at && <RowMenu chat={{ id: row.id, title: row.title, starred: row.starred, archived, kind, project: row.project }} at={menu.at} opener={menu.opener} onClose={menu.hide} onChanged={onChanged} />}
    </div>
  );
}

/**
 * Keeps an overlay inside the part of the screen that can be seen. The
 * on-screen keyboard shrinks and moves that part, and CSS cannot tell, so
 * the overlay is told where it starts and how tall it is.
 */
function useSeen(ref: RefObject<HTMLElement | null>, on: boolean) {
  useEffect(() => {
    const vv = window.visualViewport;
    const el = ref.current;
    if (!on || !vv || !el) return;
    const place = () => {
      el.style.setProperty("--seen-top", `${vv.offsetTop}px`);
      el.style.setProperty("--seen-height", `${vv.height}px`);
    };
    place();
    vv.addEventListener("resize", place);
    vv.addEventListener("scroll", place);
    return () => {
      vv.removeEventListener("resize", place);
      vv.removeEventListener("scroll", place);
    };
  }, [ref, on]);
}

type Outcome = { deleted: number; skipped: Skipped[]; failed: boolean };

/** Asks before anything is deleted, and says what goes and what stays. */
function Confirm({ n, busy, progress, onDelete, onKeep }: { n: number; busy: boolean; progress: string; onDelete: () => void; onKeep: () => void }) {
  const overlay = useRef<HTMLDivElement>(null);
  const keep = useRef<HTMLButtonElement>(null);
  useSeen(overlay, true);
  // The focus goes to Keep, a button: nothing here raises a keyboard.
  useEffect(() => keep.current?.focus({ preventScroll: true }), []);
  useEffect(() => {
    function escape(e: KeyboardEvent) {
      if (e.key === "Escape" && !busy) onKeep();
    }
    document.addEventListener("keydown", escape);
    return () => document.removeEventListener("keydown", escape);
  }, [busy, onKeep]);
  const what = count(n, "chat", "chats");
  return (
    <div className="manage-overlay" ref={overlay}>
      <div className="manage-dialog" role="alertdialog" aria-modal="true" aria-labelledby="manage-confirm-title" aria-describedby="manage-confirm-text">
        <h2 id="manage-confirm-title" className="manage-dialog-title">
          Delete {what}?
        </h2>
        <div id="manage-confirm-text" className="manage-dialog-text">
          <p>
            {n === 1 ? "Its" : "Their"} messages on every branch go, with {n === 1 ? "its" : "their"} uploaded files, artifacts and share links. A share link stops working at once.
          </p>
          <p>A file a project holds stays in the project. What Keystone remembered from {n === 1 ? "it" : "them"} stays in Memory until you forget it there.</p>
          <p>A chat that is still answering, or has a task at work, is left and named afterwards.</p>
          <p className="manage-dialog-strong">There is no undo and no trash: a deleted chat cannot be brought back. To put a chat out of the way and keep it, archive it instead.</p>
        </div>
        {progress && (
          <p className="manage-dialog-progress" role="status">
            {progress}
          </p>
        )}
        <div className="manage-dialog-row">
          <button type="button" className="button manage-danger" disabled={busy} onClick={onDelete}>
            <Icon name="trash" size={16} />
            Delete {what}
          </button>
          <button type="button" className="button" ref={keep} disabled={busy} onClick={onKeep}>
            Keep {n === 1 ? "it" : "them"}
          </button>
        </div>
      </div>
    </div>
  );
}

/** What a delete or an archive did, above the list until it is closed. */
function Report({ children, onClose }: { children: ReactNode; onClose: () => void }) {
  return (
    <div className="manage-report" role="status">
      <div className="manage-report-text">{children}</div>
      <button type="button" className="icon-button" aria-label="Close this note" title="Close" onClick={onClose}>
        <Icon name="close" size={16} />
      </button>
    </div>
  );
}

function DeleteReport({ outcome }: { outcome: Outcome }) {
  return (
    <>
      <p>
        <strong>{outcome.deleted === 0 ? "No chat was deleted." : `${count(outcome.deleted, "chat was", "chats were")} deleted.`}</strong>
        {outcome.skipped.length > 0 && ` ${count(outcome.skipped.length, "was", "were")} left:`}
      </p>
      {outcome.skipped.length > 0 && (
        <ul className="manage-report-list">
          {outcome.skipped.map((s) => (
            <li key={s.id}>
              <span className="manage-report-title">{s.title || (s.reason === "not_found" ? "A chat that is no longer here" : "New chat")}</span>: {s.why}
            </li>
          ))}
        </ul>
      )}
      {outcome.failed && <p>The rest were not tried, because the server stopped answering. Check that it is running, then select them again.</p>}
    </>
  );
}

/** The … menu in the screen's head: Select chats, then the views. */
function ViewMenu({ view, selecting, tools, narrow, onSelect, onTools, onView }: { view: View; selecting: boolean; tools: boolean; narrow: boolean; onSelect: () => void; onTools: () => void; onView: (v: View) => void }) {
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (!open) return;
    box.current?.querySelector<HTMLElement>(".menu-item")?.focus({ preventScroll: true });
    const key = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      setOpen(false);
      button.current?.focus();
    };
    const click = (e: MouseEvent) => {
      if (box.current && !box.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("keydown", key);
    document.addEventListener("mousedown", click);
    return () => {
      document.removeEventListener("keydown", key);
      document.removeEventListener("mousedown", click);
    };
  }, [open]);
  const pick = (run: () => void) => () => {
    run();
    setOpen(false);
  };
  return (
    <div className="recents-menu-wrap" ref={box}>
      <button ref={button} type="button" className="icon-button recents-more" aria-label="Select and views" title="Select and views" aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen((o) => !o)}>
        <Icon name="more" />
      </button>
      {open && (
        <div className="menu recents-menu" role="menu" aria-label="Select and views">
          <button type="button" role="menuitem" className="menu-item" onClick={pick(onSelect)}>
            <Glyph name="select" size={18} />
            {selecting ? "Done selecting" : "Select chats"}
          </button>
          {narrow && (
            <button type="button" role="menuitemcheckbox" aria-checked={tools} className="menu-item" onClick={pick(onTools)}>
              <Icon name="settings" size={18} />
              {tools ? "Hide sort and filters" : "Sort and filters"}
            </button>
          )}
          <div className="rowmenu-divider" role="separator" />
          {views.map((v) => (
            <button key={v} type="button" role="menuitemradio" aria-checked={view === v} className="menu-item recents-view" onClick={pick(() => onView(v))}>
              <span className="recents-check">{view === v && <Icon name="check" size={16} />}</span>
              {viewWords[v]}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

/** Every chat as a list: search, views, filters, sort, select, archive, delete. */
export function Chats() {
  const { refresh: refreshSidebar, lost } = useChats();
  const [params, setParams] = useSearchParams();
  const view = viewOf(params.get("view"));
  const narrow = useNarrow();
  const { seen, since } = useSeenChats();
  const [typed, setTyped] = useState("");
  const [ask, setAsk] = useState<TableAsk>({ query: "", sort: "active", order: "desc", filters: [] });
  const [status, setStatus] = useState<"loading" | "ready" | "failed">("loading");
  const [why, setWhy] = useState("");
  const [rows, setRows] = useState<TableRow[]>([]);
  const [total, setTotal] = useState(0);
  const [more, setMore] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [deleteMax, setDeleteMax] = useState(1);
  const [selecting, setSelecting] = useState(false);
  const [tools, setTools] = useState(false);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [allNote, setAllNote] = useState("");
  const [pickingAll, setPickingAll] = useState(false);
  const [confirming, setConfirming] = useState<string[] | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [working, setWorking] = useState(false);
  const [progress, setProgress] = useState("");
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const [note, setNote] = useState("");
  const [problem, setProblem] = useState("");
  const [again, setAgain] = useState(0);
  const turn = useRef(0);
  const end = useRef<HTMLDivElement>(null);
  // The sidebar's magnifier comes here to search: the box is ready to type in.
  const find = (useLocation().state as { find?: boolean } | null)?.find === true;
  const box = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (find) box.current?.focus();
  }, [find]);

  // What the table is asked: the person's search, sort and filters, and the view's filter.
  const asked = useMemo<TableAsk>(() => ({ ...ask, filters: viewFilters(view, ask.filters) as Filter[] }), [ask, view]);

  const failed = useCallback(
    (e: unknown, words: string) => {
      if (e instanceof ApiError && e.kind === "signed-out") lost();
      else setProblem(words);
    },
    [lost],
  );

  // What is typed becomes the search a moment after the last key.
  useEffect(() => {
    const t = window.setTimeout(() => {
      setAsk((a) => {
        const query = typed.trim();
        if (a.query === query) return a;
        // A new search starts by its best match; with the box cleared, by the newest.
        if (query && !a.query) return { ...a, query, sort: "match", order: "asc" };
        if (!query && a.sort === "match") return { ...a, query, sort: "active", order: "desc" };
        return { ...a, query };
      });
    }, typingPause);
    return () => window.clearTimeout(t);
  }, [typed]);

  // The first page, whenever what is asked for changes. A selection is of
  // what was on the screen, so a new search, filter or view starts with none.
  const key = `${asked.query}\n${asked.filters.join(",")}`;
  useEffect(() => {
    setPicked(new Set());
    setAllNote("");
  }, [key]);
  useEffect(() => {
    const mine = ++turn.current;
    setStatus((s) => (s === "ready" ? s : "loading"));
    chatTable(asked, 0).then(
      (page) => {
        if (mine !== turn.current) return;
        setRows(page.rows);
        setTotal(page.total);
        setMore(page.more);
        setDeleteMax(page.delete_max);
        setStatus("ready");
        setProblem("");
      },
      (e) => {
        if (mine !== turn.current) return;
        if (e instanceof ApiError && e.kind === "signed-out") return lost();
        // A server before the archive (P10-13) refuses the archived filter.
        setWhy(view === "archived" && e instanceof ApiError && e.status === 400 ? noArchiveYet : "The chats could not be read. Check that the server is running.");
        setStatus("failed");
      },
    );
  }, [asked, view, again, lost]);

  const loadMore = useCallback(() => {
    if (loadingMore || !more || status !== "ready") return;
    const mine = turn.current;
    setLoadingMore(true);
    chatTable(asked, rows.length).then(
      (page) => {
        setLoadingMore(false);
        if (mine !== turn.current) return;
        setRows((have) => {
          const seenIds = new Set(have.map((r) => r.id));
          return [...have, ...page.rows.filter((r) => !seenIds.has(r.id))];
        });
        setTotal(page.total);
        setMore(page.more && page.rows.length > 0);
      },
      (e) => {
        setLoadingMore(false);
        if (mine !== turn.current) return;
        setMore(false);
        failed(e, "The rest of the chats could not be read. Check that the server is running.");
      },
    );
  }, [asked, rows.length, more, loadingMore, status, failed]);

  // The next page is read as the end of the list comes into view.
  useEffect(() => {
    const el = end.current;
    if (!el || !more || typeof IntersectionObserver === "undefined") return;
    const watch = new IntersectionObserver((entries) => {
      if (entries.some((x) => x.isIntersecting)) loadMore();
    });
    watch.observe(el);
    return () => watch.disconnect();
  }, [more, loadMore]);

  const shownIds = useMemo(() => rows.map((r) => r.id), [rows]);
  const shownPicked = shownIds.filter((id) => picked.has(id)).length;
  const allShown = rows.length > 0 && shownPicked === rows.length;
  const narrowed = ask.query !== "" || ask.filters.length > 0;
  const archivedView = view === "archived";

  function pick(id: string, on: boolean) {
    setAllNote("");
    setPicked((have) => {
      const next = new Set(have);
      if (on) next.add(id);
      else next.delete(id);
      return next;
    });
  }

  function pickShown(on: boolean) {
    setAllNote("");
    setPicked(on ? new Set(shownIds) : new Set());
  }

  function clear() {
    setAllNote("");
    setPicked(new Set());
  }

  function chooseView(v: View) {
    const next = new URLSearchParams(params);
    if (v === "all") next.delete("view");
    else next.set("view", v);
    setParams(next, { replace: true });
    setNote("");
    setOutcome(null);
  }

  const changed = useCallback(() => {
    setAgain((n) => n + 1);
    refreshSidebar();
  }, [refreshSidebar]);

  async function pickAllMatching() {
    setPickingAll(true);
    setProblem("");
    try {
      const all = await matchingIds(asked);
      setPicked(new Set(all.ids));
      const what = narrowed ? "that match" : "you have";
      setAllNote(
        all.cut
          ? `The first ${all.ids.length.toLocaleString()} of the ${all.total.toLocaleString()} chats ${what} are selected. Act on these, then select the rest.`
          : `All ${count(all.ids.length, "chat", "chats")} ${what} ${all.ids.length === 1 ? "is" : "are"} selected.`,
      );
    } catch (e) {
      failed(e, "The chats could not be selected. Check that the server is running.");
    } finally {
      setPickingAll(false);
    }
  }

  // One request deletes at most deleteMax chats, so a larger selection goes
  // in several, one after another.
  async function remove(ids: string[]) {
    const result: Outcome = { deleted: 0, skipped: [], failed: false };
    const gone = new Set<string>();
    setDeleting(true);
    setProblem("");
    setNote("");
    const step = Math.max(1, deleteMax);
    for (let at = 0; at < ids.length; at += step) {
      if (ids.length > step) setProgress(`Deleting: ${at.toLocaleString()} of ${ids.length.toLocaleString()} done.`);
      try {
        const answer = await deleteChats(ids.slice(at, at + step));
        result.deleted += answer.deleted.length;
        result.skipped.push(...answer.skipped);
        answer.deleted.forEach((id) => gone.add(id));
      } catch (e) {
        if (e instanceof ApiError && e.kind === "signed-out") {
          lost();
          return;
        }
        result.failed = true;
        break;
      }
    }
    setDeleting(false);
    setProgress("");
    setConfirming(null);
    setOutcome(result);
    // What was left stays selected, so it can be tried again.
    setPicked((have) => new Set([...have].filter((id) => !gone.has(id))));
    setAllNote("");
    setRows((have) => have.filter((r) => !gone.has(r.id)));
    setTotal((n) => Math.max(0, n - gone.size));
    setAgain((n) => n + 1); // the list, read again from its start
    refreshSidebar();
  }

  // Archives the chats, or brings them back, one call each.
  async function setArchived(ids: string[], archived: boolean) {
    setWorking(true);
    setProblem("");
    setOutcome(null);
    let done = 0;
    let words = "";
    for (const id of ids) {
      try {
        await setChatArchived(id, archived);
        done++;
      } catch (e) {
        if (e instanceof ApiError && e.kind === "signed-out") return lost();
        words = e instanceof ApiError && e.status === 400 && e.said ? e.said : "The server stopped answering, so the rest were not tried. Check that it is running.";
        break;
      }
    }
    setWorking(false);
    const what = count(done, "chat was", "chats were");
    setNote(`${done === 0 ? "No chat was" : what} ${archived ? "archived" : "brought back"}.${words ? ` ${words}` : ""}`);
    setPicked(new Set());
    setAllNote("");
    changed();
  }

  const sortChoices = sortNames.filter((s) => s.key !== "match" || ask.query !== "");
  const empty = ask.query
    ? "No chat holds these words in its title or in one message."
    : ask.filters.length > 0
      ? "No chat fits these filters."
      : view === "archived"
        ? "No archived chats. A chat you archive waits here, out of Recents and the side menu, until you bring it back."
        : view === "pinned"
          ? "No pinned chats. Pin one from its menu to keep it at the top of the side menu."
          : "No chats yet. Start one with New chat.";
  const kindOfCount = view === "archived" ? ["archived chat", "archived chats"] : view === "pinned" ? ["pinned chat", "pinned chats"] : ["chat", "chats"];

  return (
    <div className="manage-page">
      <div className="list-head">
        <h1 className="page-title">
          Recents
          {view !== "all" && <span className="recents-view-name">{viewWords[view]}</span>}
        </h1>
        <div className="recents-head-end">
          <Link to="/" className="button button-primary">
            <Icon name="plus" size={16} />
            New chat
          </Link>
          <ViewMenu
            view={view}
            selecting={selecting}
            tools={tools}
            narrow={narrow}
            onSelect={() => {
              setSelecting((s) => !s);
              clear();
            }}
            onTools={() => setTools((t) => !t)}
            onView={chooseView}
          />
        </div>
      </div>

      <div className="manage-tools">
        <div className="manage-search-wrap">
          <Icon name="search" size={16} />
          <label className="offscreen" htmlFor="manage-search">
            Search the titles and messages of your chats
          </label>
          <input ref={box} id="manage-search" type="search" className="manage-search" placeholder="Search titles and messages" value={typed} autoComplete="off" enterKeyHint="search" onChange={(e) => setTyped(e.target.value)} />
          {typed && (
            <button type="button" className="manage-search-clear" aria-label="Clear the search" title="Clear" onClick={() => setTyped("")}>
              <Icon name="close" size={14} />
            </button>
          )}
        </div>
        <div className={tools ? "recents-tools is-open" : "recents-tools"}>
          <div className="manage-filters" role="group" aria-label="Show only">
            {filterNames.map((f) => (
              <button key={f.key} type="button" className={ask.filters.includes(f.key) ? "manage-chip is-on" : "manage-chip"} aria-pressed={ask.filters.includes(f.key)} title={f.title} onClick={() => setAsk((a) => ({ ...a, filters: a.filters.includes(f.key) ? a.filters.filter((x) => x !== f.key) : [...a.filters, f.key] }))}>
                {f.label}
              </button>
            ))}
          </div>
          <div className="manage-sort">
            <label htmlFor="manage-sort">Sort by</label>
            <select id="manage-sort" className="manage-select" value={ask.sort} onChange={(e) => setAsk((a) => ({ ...a, sort: e.target.value as Sort, order: firstOrder(e.target.value as Sort) }))}>
              {sortChoices.map((s) => (
                <option key={s.key} value={s.key}>
                  {s.label}
                </option>
              ))}
            </select>
            <button type="button" className="button manage-order" title="Turn the order round" onClick={() => setAsk((a) => ({ ...a, order: a.order === "asc" ? "desc" : "asc" }))}>
              {ask.sort === "title" ? (ask.order === "asc" ? "A to Z" : "Z to A") : ask.sort === "messages" ? (ask.order === "desc" ? "Largest first" : "Smallest first") : ask.sort === "match" ? (ask.order === "asc" ? "Best first" : "Best last") : ask.order === "desc" ? "Newest first" : "Oldest first"}
            </button>
          </div>
        </div>
      </div>

      {outcome && (
        <Report onClose={() => setOutcome(null)}>
          <DeleteReport outcome={outcome} />
        </Report>
      )}
      {note && (
        <Report onClose={() => setNote("")}>
          <p>{note}</p>
        </Report>
      )}
      {problem && (
        <p className="form-error" role="alert">
          {problem}
        </p>
      )}

      {status === "loading" && (
        <p className="quiet" aria-busy="true">
          Loading.
        </p>
      )}
      {status === "failed" && (
        <>
          <p className="quiet">{why}</p>
          <div>
            <button type="button" className="button" onClick={() => setAgain((n) => n + 1)}>
              <Icon name="retry" size={16} />
              Try again
            </button>
          </div>
        </>
      )}
      {status === "ready" && rows.length === 0 && <p className="quiet">{empty}</p>}

      {status === "ready" && rows.length > 0 && (
        <>
          <p className="manage-count" role="status">
            {narrowed ? `${count(total, `${kindOfCount[0]} matches`, `${kindOfCount[1]} match`)}` : `${count(total, kindOfCount[0], kindOfCount[1])}`}
            {ask.sort === "match" && ask.query ? (ask.order === "asc" ? ", the best match first." : ", the best match last.") : "."}
            {rows.length < total && ` ${rows.length.toLocaleString()} shown.`}
          </p>
          {selecting && (
            <div className="recents-select-all">
              <label className="manage-check manage-check-all">
                <input
                  type="checkbox"
                  checked={allShown}
                  ref={(el) => {
                    if (el) el.indeterminate = shownPicked > 0 && !allShown;
                  }}
                  onChange={(e) => pickShown(e.target.checked)}
                />
                <span>Select all shown</span>
              </label>
            </div>
          )}
          {selecting && (allShown || allNote) && (
            <div className="manage-all">
              {allNote || `All ${rows.length.toLocaleString()} shown are selected.`}{" "}
              {!allNote && total > rows.length && (
                <button type="button" className="manage-link" disabled={pickingAll} onClick={() => void pickAllMatching()}>
                  {pickingAll ? "Selecting." : narrowed ? `Select all ${total.toLocaleString()} that match` : `Select all ${total.toLocaleString()} chats`}
                </button>
              )}
              {allNote && (
                <button type="button" className="manage-link" onClick={clear}>
                  Clear the selection
                </button>
              )}
            </div>
          )}
          <div className="recents-list" role="list" aria-label="Your chats">
            {rows.map((r) => (
              <RecentRow
                key={r.id}
                row={r}
                picked={picked.has(r.id)}
                selecting={selecting}
                unread={isUnread(r, seen, since)}
                archived={archivedView}
                busy={working || deleting}
                onPick={pick}
                onChanged={changed}
                onUnarchive={(id) => void setArchived([id], false)}
                onDelete={(id) => setConfirming([id])}
              />
            ))}
          </div>
          {more && (
            <div className="manage-end" ref={end}>
              <button type="button" className="button" disabled={loadingMore} onClick={loadMore}>
                {loadingMore ? "Loading." : `Show more (${(total - rows.length).toLocaleString()} left)`}
              </button>
            </div>
          )}
        </>
      )}

      {selecting && picked.size > 0 && (
        <div className="manage-bar" role="region" aria-label="The selected chats">
          <span className="manage-bar-count">{count(picked.size, "chat", "chats")} selected</span>
          <button type="button" className="button" disabled={working} onClick={clear}>
            Clear
          </button>
          <button type="button" className="button" disabled={working} onClick={() => void setArchived(Array.from(picked), !archivedView)}>
            <Glyph name="archive" size={16} />
            {archivedView ? "Unarchive" : "Archive"}
          </button>
          <button type="button" className="button manage-danger" disabled={working} onClick={() => setConfirming(Array.from(picked))}>
            <Icon name="trash" size={16} />
            Delete
          </button>
        </div>
      )}

      {confirming && <Confirm n={confirming.length} busy={deleting} progress={progress} onDelete={() => void remove(confirming)} onKeep={() => setConfirming(null)} />}
    </div>
  );
}
