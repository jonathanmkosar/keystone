// The side menu (P10-14, after the owner's screenshots of November 29,
// 2026): the places, Pinned (chats and projects, folding), the projects,
// Recents limited by interface.sidebar_recents with View all, and a foot
// that floats over the list: a round button with the first letter of the
// person's first name, which opens Settings, and a New chat pill. Every
// chat row has the row menu (RowMenu.tsx), a small icon for its kind, and a
// dot while it is answering or has a reply this browser has not seen. The
// rules are sideMenuRules.ts's; the look is side-menu.css. No mockup draws it,
// so it is provisional.

import { useCallback, useEffect, useRef, useState } from "react";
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
import { firstInitial, isUnread, kindOf, pinnedOf, recentsDefault, recentsLimit, recentsOf, type Kind } from "./sideMenuRules";
import { ChatsLoading } from "./Loading";
import { waymarksLink } from "./waymarksLink";
import "./side-menu.css";

/** A place at the top of the menu. Shell.tsx lists them, for its titles too. */
export type Place = { to: string; label: string; icon: IconName };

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

function ChatRow({ chat, info, unread, onChanged }: { chat: Chat; info?: KindInfo; unread: boolean; onChanged: (what: Change) => void }) {
  const menu = useRowMenu();
  const name = titleOf(chat);
  const kind = info?.kind ?? "chat";
  return (
    <div className={menu.open ? "side-row is-menu" : "side-row"}>
      <NavLink to={`/chats/${chat.id}`} className="nav side-link" title={chat.title || undefined} {...menu.press}>
        <KindIcon kind={kind} />
        <span className={chat.title ? "nav-text" : "nav-text nav-untitled"}>{name}</span>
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
  const { status, chats, more, lost } = useChats();
  const { projects } = useProjects(lost);
  const { seen, since } = useSeenChats();
  const [waymarks, setWaymarks] = useState("");
  const [limit, setLimit] = useState(recentsDefault);
  const [pinnedOpen, setPinnedOpen] = useState(readPinnedOpen);
  const [moved, setMoved] = useState(0);
  const inSettings = location.pathname === "/settings" || location.pathname.startsWith("/settings/");

  // The Waymarks link and how many recents to list, read when the menu is
  // drawn and again on leaving Settings, where the count may have changed.
  useEffect(() => {
    if (inSettings) return;
    let live = true;
    listSettings().then(
      (r) => {
        if (!live) return;
        setWaymarks(waymarksLink(r.settings));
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
  const pinned = pinnedOf(listed, withPins(projects));
  const recents = recentsOf(listed, limit, more);
  const shownIds = [...pinned.chats, ...recents.chats].map((c) => c.id);
  const kinds = useKinds(shownIds, pinned.chats.map((c) => c.id), `${moved}:${projects.length}:${projects.map((p) => p.chats).join(",")}`);
  const hasPinned = pinned.chats.length + pinned.projects.length > 0;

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

  const row = (c: Chat) => <ChatRow key={c.id} chat={c} info={kinds.get(c.id)} unread={c.id !== openId && isUnread(c, seen, since)} onChanged={changed} />;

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
          const link = (
            <NavLink key={p.to} to={p.to} end className="nav">
              <Icon name={p.icon} />
              {p.label}
            </NavLink>
          );
          // Waymarks' own page is a quick link at the end of the Memory
          // row, not a row of its own, while it is the person's knowledge
          // store (the owner, November 27, 2026: "the menu is too crowded").
          if (p.to !== "/memory" || !waymarks) return link;
          return (
            <div key={p.to} className="nav-with-end">
              {link}
              <a href={waymarks} className="icon-button nav-end" target="_blank" rel="noopener noreferrer" aria-label="Open Waymarks in a new tab" title="Open Waymarks">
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
      <SidebarProjects />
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
