// The side menu (P10-14, after the owner's screenshots of November 29,
// 2026): the places, Pinned (chats and projects, folding), the projects,
// Recents limited by interface.sidebar_recents with View all, and a foot
// that floats over the list: a round button with the first letter of the
// person's first name, which opens Settings, and a New chat pill. Every
// chat row has the row menu (RowMenu.tsx), a small icon for its kind, and a
// dot while it is answering or has a reply this browser has not seen. The
// rules are sideMenuRules.ts's; the look is side-menu.css.
//
// Since decision 1015 it follows the owner's boards "Side menu, sub-agents
// tucked under their chat" and "Phone menu, 44 px rows": a sub-agent's chat
// is under the chat that started it, behind a count at that row's end, and
// the Agents row says how many agents are running.

import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { Link, NavLink, useLocation, useMatch } from "react-router";
import { ApiError, listSettings, type Chat, type Person } from "./api";
import { isArchived, isPinnedProject, pinProject } from "./archiveCalls";

/** The projects as the rules read them: pinned as the server says, through the contract's own test. */
function withPins<P extends object>(projects: readonly P[]): (P & { pinned: boolean })[] {
  return projects.map((p) => ({ ...p, pinned: isPinnedProject(p) }));
}
import { titleOf, useChats } from "./chats";
import { Icon, type IconName } from "./Icon";
import { ImportedTag } from "./Imported";
import { chatTable, type TableAsk } from "./manageCalls";
import { Mark } from "./Mark";
import { SidebarProjects } from "./Projects";
import { refreshProjects, useProjects } from "./projectStore";
import { KindIcon, MenuLayer, MoreButton, RowDot, RowMenu, useRowMenu, type Change } from "./RowMenu";
import { sawChat, useSeenChats } from "./seen";
import {
  firstInitial,
  isUnread,
  kindOf,
  parentIn,
  pinnedOf,
  recentsDefault,
  recentsLimit,
  recentsOf,
  runningWords,
  subagentsWords,
  toggled,
  tuckSubagents,
  tuckedTitle,
  withOpen,
  type Kind,
} from "./sideMenuRules";
import { ChatsLoading } from "./Loading";
import { InView } from "./ViewGuard"; // P15-04
import { useHasView } from "./viewsCalls";
import { ownWaymarks } from "./memoryCalls";
import { waymarksLink, waymarksTarget } from "./waymarksLink";
import "./side-menu.css";

/** A place at the top of the menu. Shell.tsx lists them, for its titles too. */
export type Place = { to: string; label: string; icon: IconName };

const noProjects: ReturnType<typeof useProjects>["projects"] = [];

const pinnedOpenKey = "keystone.sidebar.pinned";

function readPinnedOpen(): boolean {
  try {
    return localStorage.getItem(pinnedOpenKey) !== "closed";
  } catch {
    return true;
  }
}

type KindInfo = { kind: Kind; project?: { id: string; name: string } };

const tableAsk: TableAsk = { query: "", sort: "active", order: "desc", filters: [] };

/**
 * The kind of each chat the menu shows. The chats list does not say it, so
 * the chats table is read for the chats not yet known, and again when
 * `again` changes (a row's menu moved a chat, or the projects changed). A
 * chat the table does not list is a plain chat.
 */
function useKinds(ids: string[], pinned: string[], again: unknown): Map<string, KindInfo> {
  const known = useRef(new Map<string, KindInfo>());
  const asked = useRef<unknown>(undefined);
  const [, setTick] = useState(0);
  const key = ids.join(",");
  useEffect(() => {
    const fresh = asked.current !== again;
    if (!fresh && ids.every((id) => known.current.has(id))) return;
    let live = true;
    const t = window.setTimeout(() => {
      asked.current = again;
      const asks = [chatTable(tableAsk, 0)];
      if (pinned.some((id) => fresh || !known.current.has(id))) asks.push(chatTable({ ...tableAsk, filters: ["starred"] }, 0));
      Promise.all(asks).then(
        (pages) => {
          for (const page of pages) for (const r of page.rows) known.current.set(r.id, { kind: kindOf(r), project: r.project });
          for (const id of ids) if (!known.current.has(id)) known.current.set(id, { kind: "chat" });
          if (live) setTick((n) => n + 1);
        },
        () => {
          // Without the table every row is drawn as a plain chat.
        },
      );
    }, 300);
    return () => {
      live = false;
      window.clearTimeout(t);
    };
    // ids and pinned are read through key; again asks once more.
  }, [key, again]);
  return known.current;
}

/**
 * A chat's row. `nested` is a sub-agent's chat under the chat that started
 * it: smaller and quieter, a sub-agent whatever the table says, and named
 * without the "Sub-agent: " its title opens with. Its dot and its menu are
 * any row's.
 */
function ChatRow({ chat, info, unread, nested = false, onChanged }: { chat: Chat; info?: KindInfo; unread: boolean; nested?: boolean; onChanged: (what: Change) => void }) {
  const menu = useRowMenu();
  const name = titleOf(chat);
  const kind = nested ? "subagent" : (info?.kind ?? "chat");
  const row = ["side-row", nested ? "is-nested" : "", menu.open ? "is-menu" : ""].filter(Boolean).join(" ");
  return (
    <div className={row}>
      <NavLink to={`/chats/${chat.id}`} className="nav side-link" title={chat.title || undefined} {...menu.press}>
        <KindIcon kind={kind} size={nested ? 14 : 16} />
        <span className={chat.title ? "nav-text" : "nav-text nav-untitled"}>{nested ? tuckedTitle(name) : name}</span>
        <ImportedTag chat={chat} />
        <RowDot busy={chat.busy} unread={unread} />
      </NavLink>
      <MoreButton title={name} open={menu.open} onOpen={menu.show} />
      {menu.at && (
        <RowMenu
          chat={{ id: chat.id, title: chat.title, starred: chat.starred, archived: isArchived(chat), kind, project: info?.project }}
          at={menu.at}
          opener={menu.opener}
          onClose={menu.hide}
          onChanged={onChanged}
        />
      )}
    </div>
  );
}

/** A pinned project's row: it opens the project, and its menu takes the pin off. */
function ProjectRow({ id, name }: { id: string; name: string }) {
  const { lost } = useChats();
  const menu = useRowMenu();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  async function unpin() {
    setBusy(true);
    setProblem("");
    try {
      await pinProject(id, false);
      await refreshProjects(lost);
      menu.hide();
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") lost();
      else setProblem(e instanceof ApiError && e.status === 400 && e.said ? e.said : "The pin could not be taken off. Check that the server is running.");
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className={menu.open ? "side-row is-menu" : "side-row"}>
      <NavLink to={`/projects/${id}`} className="nav side-link side-project" title={name} {...menu.press}>
        <KindIcon kind="project" />
        <span className="nav-text">{name}</span>
        <span className="side-project-caret" aria-hidden="true">
          <Icon name="caret" size={16} />
        </span>
      </NavLink>
      <MoreButton title={name} open={menu.open} onOpen={menu.show} />
      {menu.at && (
        <MenuLayer at={menu.at} opener={menu.opener} busy={busy} onClose={menu.hide}>
          <div className="rowmenu-list" role="menu" aria-label={`${name}: what to do`}>
            <Link to={`/projects/${id}`} role="menuitem" className="menu-item" onClick={menu.hide}>
              <Icon name="projects" size={18} />
              <span className="rowmenu-item-name">Open the project</span>
            </Link>
            <button type="button" role="menuitem" className="menu-item" disabled={busy} onClick={() => void unpin()}>
              <Icon name="pin" size={18} />
              <span className="rowmenu-item-name">Unpin</span>
            </button>
            {problem && (
              <p className="rowmenu-problem" role="alert">
                {problem}
              </p>
            )}
          </div>
        </MenuLayer>
      )}
    </div>
  );
}

/** The side menu, inside the frame's sidebar. `onClose` closes it (the drawer on a phone). */
export function SideMenu({ person, places, onClose }: { person: Person; places: Place[]; onClose: () => void }) {
  const location = useLocation();
  const openId = useMatch("/chats/:id")?.params.id;
  const { status, chats, more, running, lost } = useChats();
  const { projects: allProjects } = useProjects(lost);
  const projects = useHasView("projects") ? allProjects : noProjects; // P15-04: none without the view
  const { seen, since } = useSeenChats();
  const [waymarks, setWaymarks] = useState("");
  const [limit, setLimit] = useState(recentsDefault);
  const [pinnedOpen, setPinnedOpen] = useState(readPinnedOpen);
  const [moved, setMoved] = useState(0);
  // The chats whose sub-agents are showing. Closed until asked, and for
  // this page only.
  const [subsOpen, setSubsOpen] = useState<ReadonlySet<string>>(() => new Set());
  const inSettings = location.pathname === "/settings" || location.pathname.startsWith("/settings/");

  // The Waymarks link and how many recents to list, read when the menu is
  // drawn and again on leaving Settings, where the count may have changed.
  useEffect(() => {
    if (inSettings) return;
    let live = true;
    Promise.all([listSettings(), ownWaymarks().catch(() => "")]).then(
      ([r, inside]) => {
        if (!live) return;
        setWaymarks(waymarksLink(r.settings, inside));
        setLimit(recentsLimit(r.settings));
      },
      () => {}, // no settings: no link, and the default count
    );
    return () => {
      live = false;
    };
  }, [inSettings]);

  // The open chat is seen, up to its last message, while it is open.
  const openActive = chats.find((c) => c.id === openId)?.active;
  useEffect(() => {
    if (openId && openActive) sawChat(openId, openActive);
  }, [openId, openActive]);

  // Archived and pinned as the contract's own tests read them (archiveCalls.ts).
  const listed = chats.map((c) => ({ ...c, archived: isArchived(c) }));
  // A sub-agent's chat is under the chat that started it, not a row of its
  // own, so Pinned and Recents are made from the rest (decision 1015).
  const { top, under } = tuckSubagents(listed);
  const pinned = pinnedOf(top, withPins(projects));
  const recents = recentsOf(top, limit, more);
  const rows = [...pinned.chats, ...recents.chats];
  // The kinds of the rows, and of the sub-agents' chats that are showing,
  // whose menus say which project they are in.
  const shownIds = [...rows.map((c) => c.id), ...rows.flatMap((c) => (subsOpen.has(c.id) ? (under.get(c.id) ?? []).map((s) => s.id) : []))];
  const kinds = useKinds(shownIds, pinned.chats.map((c) => c.id), `${moved}:${projects.length}:${projects.map((p) => p.chats).join(",")}`);
  const hasPinned = pinned.chats.length + pinned.projects.length > 0;

  // The open chat's own parent opens itself, so the open chat is in sight
  // when it is opened. The count button still folds it afterwards.
  const openParent = parentIn(under, openId);
  useLayoutEffect(() => {
    if (openParent) setSubsOpen((open) => withOpen(open, openParent));
  }, [openParent, openId]);

  const changed = useCallback((what: Change) => {
    if (what === "project") setMoved((n) => n + 1);
  }, []);

  function togglePinned() {
    setPinnedOpen((open) => {
      try {
        localStorage.setItem(pinnedOpenKey, open ? "closed" : "open");
      } catch {
        // Remembered for this page only.
      }
      return !open;
    });
  }

  const unread = (c: Chat) => c.id !== openId && isUnread(c, seen, since);

  // A row and, when its chat started sub-agents, the count at its end that
  // opens their chats under it.
  const row = (c: Chat) => {
    const subs = under.get(c.id);
    if (!subs) return <ChatRow key={c.id} chat={c} info={kinds.get(c.id)} unread={unread(c)} onChanged={changed} />;
    const open = subsOpen.has(c.id);
    const words = subagentsWords(subs.length);
    return (
      <div key={c.id} className="side-group">
        <div className="side-line">
          <ChatRow chat={c} info={kinds.get(c.id)} unread={unread(c)} onChanged={changed} />
          <button type="button" className="side-subs" aria-label={words} title={words} aria-expanded={open} onClick={() => setSubsOpen((was) => toggled(was, c.id))}>
            {subs.length}
            <Icon name={open ? "chevron" : "caret"} size={14} />
          </button>
        </div>
        {open && (
          <div className="side-nested" role="group" aria-label={`Sub-agents of ${titleOf(c)}`}>
            {subs.map((s) => (
              <ChatRow key={s.id} chat={s} info={kinds.get(s.id)} unread={unread(s)} nested onChanged={changed} />
            ))}
          </div>
        )}
      </div>
    );
  };

  return (
    <>
      <div className="sidebar-head">
        <Link to="/" className="brand">
          <Mark size={30} />
          <span className="wordmark">Keystone</span>
        </Link>
        <div className="sidebar-head-end">
          <Link to="/chats" state={{ find: true }} className="icon-button search-button" aria-label="Search chats" title="Search chats">
            <Icon name="search" />
          </Link>
          <button type="button" className="icon-button close-sidebar" aria-label="Close sidebar" onClick={onClose}>
            <Icon name="sidebar" />
          </button>
        </div>
      </div>
      <div className="nav-group">
        {places.map((p) => {
          // How many agents are running, at the end of the Agents row, and
          // nothing there when none is (decision 1015).
          const count = p.to === "/agents" ? runningWords(running) : "";
          const link = (
            <NavLink key={p.to} to={p.to} end={p.to !== "/memory" && p.to !== "/skills"} className="nav">
              <Icon name={p.icon} />
              {p.label}
              {count && <span className="nav-count">{count}</span>}
            </NavLink>
          );
          // Waymarks' own page is a quick link at the end of the Memory
          // row, not a row of its own, while it is the person's knowledge
          // store (the owner, November 27, 2026: "the menu is too crowded").
          if (p.to !== "/memory" || !waymarks) return link;
          return (
            <div key={p.to} className="nav-with-end">
              {link}
              <a href={waymarks} className="icon-button nav-end" {...waymarksTarget(waymarks)} aria-label="Open Waymarks" title="Open Waymarks">
                <Icon name="open" size={16} />
              </a>
            </div>
          );
        })}
      </div>
      {hasPinned && (
        <div className="nav-group side-pinned">
          <button type="button" className="nav-heading side-heading-button" aria-expanded={pinnedOpen} onClick={togglePinned}>
            <span>Pinned</span>
            <span className={pinnedOpen ? "side-fold is-open" : "side-fold"} aria-hidden="true">
              <Icon name="chevron" size={14} />
            </span>
          </button>
          {pinnedOpen && (
            <>
              {pinned.projects.map((p) => (
                <ProjectRow key={p.id} id={p.id} name={p.name} />
              ))}
              {pinned.chats.map(row)}
            </>
          )}
        </div>
      )}
      <InView id="projects"><SidebarProjects /></InView>
      <div className="nav-group nav-grow">
        {status !== "loading" && <div className="nav-heading">Recents</div>}
        {recents.chats.map(row)}
        {status === "ready" && (recents.chats.length > 0 || recents.more) && (
          <Link to="/chats" className="nav nav-more side-view-all">
            View all
            <Icon name="caret" size={14} />
          </Link>
        )}
        {status === "ready" && recents.chats.length === 0 && !recents.more && <p className="nav-empty">{hasPinned ? "No other chats." : "No chats yet."}</p>}
        {status === "loading" && <ChatsLoading />}
        {status === "failed" && <p className="nav-empty">The chats could not be read.</p>}
      </div>
      <div className="side-foot">
        <NavLink to="/settings" className="side-initial" aria-label={`Settings for ${person.name}`} title="Settings">
          <span aria-hidden="true">{firstInitial(person.name)}</span>
        </NavLink>
        <Link to="/" className="side-new">
          <Icon name="plus" size={18} />
          New chat
        </Link>
      </div>
    </>
  );
}
