// A chat row's menu (P10-14), one component for the side menu and the
// Recents screen. It opens from the row's … button, a long press on a phone,
// or a right-click, and shows a card with the chat's title and the opening
// lines of its last reply, and under it the menu: Pin, Rename, Share, Add to
// project, Archive, Delete. Rename, Share, the project and Delete open in the
// same place, with a way back. There is no mockup: it is built from the
// tokens after the owner's screenshots of November 29, 2026, and is
// provisional. docs/architecture/web.md describes it; the look is
// side-menu.css.

import { useCallback, useEffect, useLayoutEffect, useRef, useState, type FormEvent, type MouseEvent, type PointerEvent, type ReactNode, type RefObject } from "react";
import { createPortal } from "react-dom";
import { Link, useMatch, useNavigate } from "react-router";
import { ApiError, deleteChat, type Chat, listSettings, moveChat, openChat, renameChat, starChat } from "./api";
import { archiveChat, isArchived } from "./archiveCalls";
import { useChats } from "./chats";
import { Icon, type IconName } from "./Icon";
import { CopyButton } from "./Markdown";
import { useNarrow } from "./PhoneSheet";
import { keepChatProject, refreshProjects, useProjects } from "./projectStore";
import { addressOf, makeLink, type MadeLink, type ShareView } from "./share";
import { kindIcon, kindWords, openingLines, type Kind } from "./sideMenuRules";
import { InView } from "./ViewGuard"; // P15-04
import "./share.css";

/** How long a finger rests on a row before its menu opens. */
const longPress = 450;

/** What the menu needs to know of a chat. */
export type MenuChat = {
  id: string;
  title: string;
  starred: boolean;
  archived: boolean;
  kind: Kind;
  /** The project it is in, when that is known. */
  project?: { id: string; name: string };
};

/** What is said when the server cannot archive yet. */
export const noArchiveYet = "This Keystone's server does not keep archived chats yet.";

/**
 * Archives a chat, or brings it back, and says so when the server cannot:
 * a server before P10-13 refuses the field as a body it does not take, or
 * ignores it.
 */
export async function setChatArchived(id: string, archived: boolean): Promise<Chat> {
  let got: Chat;
  try {
    got = await archiveChat(id, archived);
  } catch (e) {
    if (e instanceof ApiError && e.status === 400 && e.code === "bad_request") throw new ApiError("failed", 400, "no_archive", noArchiveYet);
    throw e;
  }
  if (isArchived(got) !== archived) throw new ApiError("failed", 400, "no_archive", noArchiveYet);
  return got;
}

/** What a menu did, so the screen it was opened from can read its list again. */
export type Change = "pin" | "rename" | "project" | "archive" | "delete";

// Two shapes Icon.tsx does not have, drawn the same way: 24 by 24, stroked
// in the current colour. They are kept here so the shared icon file is not
// changed by two items at once.
const glyphs = {
  archive: (
    <>
      <rect x="3" y="4" width="18" height="5" rx="1.5" />
      <path d="M5 9v10a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V9M10 13h4" />
    </>
  ),
  share: <path d="M12 15V4M8 8l4-4 4 4M5 12v7a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-7" />,
  // Select chats: a box with a tick, so it is not read as the views' checks.
  select: (
    <>
      <rect x="4" y="4" width="16" height="16" rx="3" />
      <path d="m8.5 12.5 2.5 2.5 4.5-5" />
    </>
  ),
};

export function Glyph({ name, size = 20 }: { name: keyof typeof glyphs; size?: number }) {
  return (
    <svg className="ico" width={size} height={size} viewBox="0 0 24 24" aria-hidden="true">
      {glyphs[name]}
    </svg>
  );
}

/** A kind's small icon, named for a screen reader. */
export function KindIcon({ kind, size = 16 }: { kind: Kind; size?: number }) {
  return (
    <span className={`kind-icon is-${kind}`} role="img" aria-label={kindWords[kind]} title={kindWords[kind]}>
      <Icon name={kindIcon[kind]} size={size} />
    </span>
  );
}

/** The dot at a row's end: a ring while the chat is answering, a dot while it has a reply this browser has not seen. */
export function RowDot({ busy, unread }: { busy: boolean; unread: boolean }) {
  if (busy) {
    return (
      <span className="row-dot is-running" title="Answering">
        <span className="offscreen">, answering</span>
      </span>
    );
  }
  if (!unread) return null;
  return (
    <span className="row-dot" title="A reply you have not seen">
      <span className="offscreen">, new</span>
    </span>
  );
}

/**
 * How a row's menu is opened: `show` from its … button, and `press`, spread
 * on the row, for a long press on a touch screen and a right-click. After a
 * long press the tap that ends it does not also open the chat.
 */
export function useRowMenu() {
  const [at, setAt] = useState<DOMRect | null>(null);
  const opener = useRef<HTMLElement | null>(null);
  const timer = useRef<number | undefined>(undefined);
  const start = useRef<{ x: number; y: number } | null>(null);
  const swallow = useRef(false);

  const show = useCallback((el: HTMLElement) => {
    opener.current = el;
    setAt(el.getBoundingClientRect());
  }, []);
  const hide = useCallback(() => setAt(null), []);
  useEffect(() => () => window.clearTimeout(timer.current), []);

  function cancel() {
    window.clearTimeout(timer.current);
    start.current = null;
  }

  const press = {
    onPointerDown(e: PointerEvent<HTMLElement>) {
      swallow.current = false;
      if (e.pointerType !== "touch") return;
      const el = e.currentTarget;
      start.current = { x: e.clientX, y: e.clientY };
      window.clearTimeout(timer.current);
      timer.current = window.setTimeout(() => {
        swallow.current = true;
        show(el);
      }, longPress);
    },
    onPointerMove(e: PointerEvent<HTMLElement>) {
      const s = start.current;
      if (s && Math.hypot(e.clientX - s.x, e.clientY - s.y) > 10) cancel();
    },
    onPointerUp: cancel,
    onPointerCancel: cancel,
    onContextMenu(e: MouseEvent<HTMLElement>) {
      e.preventDefault();
      cancel();
      show(e.currentTarget);
    },
    onClickCapture(e: MouseEvent<HTMLElement>) {
      if (!swallow.current) return;
      swallow.current = false;
      e.preventDefault();
      e.stopPropagation();
    },
  };

  return { open: at !== null, at, opener, show, hide, press };
}

/** The … button at a row's end. */
export function MoreButton({ title, open, onOpen }: { title: string; open: boolean; onOpen: (el: HTMLElement) => void }) {
  return (
    <button
      type="button"
      className="icon-button row-more"
      aria-label={`More for ${title}`}
      title="More"
      aria-haspopup="menu"
      aria-expanded={open}
      onClick={(e) => {
        e.preventDefault();
        e.stopPropagation();
        onOpen(e.currentTarget);
      }}
    >
      <Icon name="more" size={18} />
    </button>
  );
}

type Step = "menu" | "rename" | "share" | "project" | "delete";

function Item({ icon, glyph, danger, onClick, disabled, children }: { icon?: IconName; glyph?: keyof typeof glyphs; danger?: boolean; disabled?: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <button type="button" role="menuitem" className={danger ? "menu-item menu-item-danger" : "menu-item"} disabled={disabled} onClick={onClick}>
      {icon ? <Icon name={icon} size={18} /> : glyph ? <Glyph name={glyph} size={18} /> : null}
      <span className="rowmenu-item-name">{children}</span>
    </button>
  );
}

/** Where the menu stands: beside its row on a wide screen, across the screen near its row on a phone. */
function usePlace(box: RefObject<HTMLDivElement | null>, at: DOMRect, narrow: boolean) {
  const [place, setPlace] = useState<{ top: number; left: number; width?: number } | null>(null);
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    const measure = () => {
      const vw = window.innerWidth;
      const vh = window.visualViewport?.height ?? window.innerHeight;
      const h = el.offsetHeight;
      const edge = 12;
      if (narrow) {
        const width = Math.min(vw - 2 * edge, 420);
        setPlace({ left: (vw - width) / 2, width, top: Math.max(edge, Math.min(at.top - 8, vh - h - edge)) });
        return;
      }
      const w = el.offsetWidth;
      const left = at.right + 6 + w <= vw - edge ? at.right + 6 : Math.max(edge, at.left - w - 6);
      setPlace({ left, top: Math.max(edge, Math.min(at.top, vh - h - edge)) });
    };
    measure();
    const watch = new ResizeObserver(measure);
    watch.observe(el);
    return () => watch.disconnect();
  }, [box, at, narrow]);
  return place;
}

/**
 * A menu's layer, drawn into the body over a scrim, beside the row that
 * opened it: the place, the scrim, Escape and the focus going back. The row
 * menu below is drawn in it, and so is a pinned project's.
 */
export function MenuLayer({ at, opener, busy = false, onEscape, onClose, children }: { at: DOMRect; opener: RefObject<HTMLElement | null>; busy?: boolean; onEscape?: () => void; onClose: () => void; children: ReactNode }) {
  const narrow = useNarrow();
  const box = useRef<HTMLDivElement>(null);
  const place = usePlace(box, at, narrow);
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || busy) return;
      e.preventDefault();
      (onEscape ?? onClose)();
    };
    document.addEventListener("keydown", key);
    return () => document.removeEventListener("keydown", key);
  }, [busy, onEscape, onClose]);
  useEffect(() => {
    const back = opener.current;
    return () => {
      if (back && document.contains(back)) back.focus({ preventScroll: true });
    };
  }, [opener]);
  return createPortal(
    <div className={narrow ? "rowmenu-layer is-phone" : "rowmenu-layer"}>
      <button type="button" className="rowmenu-scrim" aria-label="Close" tabIndex={-1} onClick={() => !busy && onClose()} />
      <div ref={box} className="rowmenu-stack" style={place ? { top: place.top, left: place.left, width: place.width } : { visibility: "hidden" }}>
        {children}
      </div>
    </div>,
    document.body,
  );
}

/**
 * The row menu. `onChanged` is told
 * what was done once the server has done it; the chats list of the side
 * menu is kept up to date here.
 */
export function RowMenu({ chat, at, opener, onClose, onChanged }: { chat: MenuChat; at: DOMRect; opener: RefObject<HTMLElement | null>; onClose: () => void; onChanged?: (what: Change) => void }) {
  const { put, drop, refresh, lost } = useChats();
  const { projects } = useProjects(lost);
  const navigate = useNavigate();
  const openId = useMatch("/chats/:id")?.params.id;
  const list = useRef<HTMLDivElement>(null);
  const [step, setStep] = useState<Step>("menu");
  const [peek, setPeek] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const [title, setTitle] = useState(chat.title);
  const [view, setView] = useState<ShareView>("live");
  const [made, setMade] = useState<MadeLink | null>(null);
  const name = chat.title || "New chat";

  // The opening lines of the last reply, read when the menu opens.
  useEffect(() => {
    let live = true;
    openChat(chat.id).then(
      (got) => live && setPeek(openingLines(got.messages)),
      (e: unknown) => {
        if (!live) return;
        if (e instanceof ApiError && e.kind === "signed-out") lost();
        else setPeek("");
      },
    );
    return () => {
      live = false;
    };
  }, [chat.id, lost]);

  // The share link's view starts as the person's setting says.
  useEffect(() => {
    if (step !== "share") return;
    let live = true;
    listSettings().then(
      ({ settings }) => {
        const v = settings.find((s) => s.key === "share.default_view")?.value;
        if (live && (v === "live" || v === "snapshot")) setView(v);
      },
      () => {},
    );
    return () => {
      live = false;
    };
  }, [step]);

  // The focus goes to the first thing in each step: a button, which raises
  // no on-screen keyboard.
  useEffect(() => {
    list.current?.querySelector<HTMLElement>("button:not(:disabled)")?.focus({ preventScroll: true });
  }, [step]);
  const escape = useCallback(() => (step === "menu" ? onClose() : setStep("menu")), [step, onClose]);

  function failed(e: unknown, fallback: string) {
    if (e instanceof ApiError && e.kind === "signed-out") lost();
    else if (e instanceof ApiError && (e.status === 400 || e.status === 409) && e.said) setProblem(e.said);
    else setProblem(fallback);
  }

  async function act(what: Change | null, run: () => Promise<boolean | void>, fallback: string) {
    setBusy(true);
    setProblem("");
    try {
      const keepOpen = await run();
      if (what) onChanged?.(what);
      if (keepOpen !== true) onClose();
    } catch (e) {
      failed(e, fallback);
    } finally {
      setBusy(false);
    }
  }

  const pin = () =>
    act(
      "pin",
      async () => {
        put(await starChat(chat.id, !chat.starred));
      },
      "The pin could not be changed. Check that the server is running.",
    );

  const rename = (e: FormEvent) => {
    e.preventDefault();
    const t = title.trim();
    if (t === "" || t === chat.title) return setStep("menu");
    void act(
      "rename",
      async () => {
        put(await renameChat(chat.id, t));
      },
      "The chat could not be renamed. Check that the server is running.",
    );
  };

  const archive = () =>
    act(
      "archive",
      async () => {
        const want = !chat.archived;
        await setChatArchived(chat.id, want);
        if (want) drop(chat.id);
        else refresh();
      },
      chat.archived ? "The chat could not be brought back. Check that the server is running." : "The chat could not be archived. Check that the server is running.",
    );

  const remove = () =>
    act(
      "delete",
      async () => {
        await deleteChat(chat.id);
        drop(chat.id);
        if (openId === chat.id) navigate("/");
      },
      "The chat could not be deleted. Check that the server is running.",
    );

  const move = (projectId: string, into: boolean) =>
    act(
      "project",
      async () => {
        const got = await moveChat(projectId, chat.id, into);
        keepChatProject(chat.id, got.project);
        await refreshProjects(lost);
      },
      "The chat could not be moved. Check that the server is running.",
    );

  const share = () =>
    act(
      null, // a link changes nothing in a list
      async () => {
        setMade(await makeLink(chat.id, view));
        return true;
      },
      "The link could not be made. Check that the server is running.",
    );

  const others = projects.filter((p) => !p.archived && p.id !== chat.project?.id);
  const back = (
    <button type="button" className="menu-item rowmenu-back" disabled={busy} onClick={() => setStep("menu")}>
      <span className="rowmenu-back-arrow">
        <Icon name="caret" size={16} />
      </span>
      <span className="rowmenu-item-name">Back</span>
    </button>
  );

  let body: ReactNode;
  if (step === "rename") {
    body = (
      <form className="rowmenu-form" onSubmit={rename}>
        {back}
        <label className="rowmenu-label" htmlFor={`rowmenu-title-${chat.id}`}>
          Title
        </label>
        <input id={`rowmenu-title-${chat.id}`} className="input rowmenu-input" value={title} maxLength={200} autoComplete="off" onChange={(e) => setTitle(e.target.value)} />
        <div className="menu-row">
          <button type="submit" className="button button-primary" disabled={busy || title.trim() === ""}>
            Save
          </button>
        </div>
      </form>
    );
  } else if (step === "share") {
    body = (
      <div className="rowmenu-form">
        {back}
        <p className="rowmenu-note">Anyone with the link can read this chat without signing in, and nothing else of yours.</p>
        <fieldset className="share-views">
          <legend className="share-legend">The link shows</legend>
          <label className="share-choice">
            <input type="radio" name={`rowmenu-share-${chat.id}`} checked={view === "live"} onChange={() => setView("live")} />
            <span>The chat as it is when opened</span>
          </label>
          <label className="share-choice">
            <input type="radio" name={`rowmenu-share-${chat.id}`} checked={view === "snapshot"} onChange={() => setView("snapshot")} />
            <span>The chat as it is now</span>
          </label>
        </fieldset>
        {made ? (
          <div className="share-made" role="status">
            <input className="input share-address" readOnly value={addressOf(made.path)} aria-label="The link" onFocus={(e) => e.currentTarget.select()} />
            <CopyButton text={addressOf(made.path)} label="Copy link" />
            <p className="share-hint">This is the only time the link is shown. Copy it now.</p>
          </div>
        ) : (
          <div className="menu-row">
            <button type="button" className="button button-primary" disabled={busy} onClick={() => void share()}>
              {busy ? "Working…" : "Make a link"}
            </button>
          </div>
        )}
        <Link to="/settings/sharing" className="rowmenu-link" onClick={onClose}>
          All your links
        </Link>
      </div>
    );
  } else if (step === "project") {
    body = (
      <>
        {back}
        {chat.project && (
          <Item icon="close" disabled={busy} onClick={() => void move(chat.project!.id, false)}>
            Take it out of {chat.project.name}
          </Item>
        )}
        {others.map((p) => (
          <Item key={p.id} icon="projects" disabled={busy} onClick={() => void move(p.id, true)}>
            {p.name}
          </Item>
        ))}
        {others.length === 0 && !chat.project && (
          <p className="rowmenu-note">
            You have no projects yet.{" "}
            <Link to="/projects" onClick={onClose}>
              Make one
            </Link>
          </p>
        )}
      </>
    );
  } else if (step === "delete") {
    body = (
      <div className="rowmenu-form">
        {back}
        <p className="rowmenu-note">
          Delete <strong>{name}</strong>? Its messages, uploaded files, artifacts and share links go. There is no undo.
        </p>
        <div className="menu-row">
          <button type="button" className="button button-danger" disabled={busy} onClick={() => void remove()}>
            <Icon name="trash" size={16} />
            Delete
          </button>
          <button type="button" className="button" disabled={busy} onClick={() => setStep("menu")}>
            Keep it
          </button>
        </div>
      </div>
    );
  } else {
    body = (
      <>
        <Item icon="pin" disabled={busy} onClick={() => void pin()}>
          {chat.starred ? "Unpin" : "Pin"}
        </Item>
        <Item icon="pencil" disabled={busy} onClick={() => setStep("rename")}>
          Rename
        </Item>
        <Item glyph="share" disabled={busy} onClick={() => setStep("share")}>
          Share
        </Item>
        <InView id="projects">
          <Item icon="projects" disabled={busy} onClick={() => setStep("project")}>
            {chat.project ? "Move to project" : "Add to project"}
          </Item>
        </InView>
        <Item glyph="archive" disabled={busy} onClick={() => void archive()}>
          {chat.archived ? "Unarchive" : "Archive"}
        </Item>
        <div className="rowmenu-divider" role="separator" />
        <Item icon="trash" danger disabled={busy} onClick={() => setStep("delete")}>
          Delete
        </Item>
      </>
    );
  }

  return (
    <MenuLayer at={at} opener={opener} busy={busy} onEscape={escape} onClose={onClose}>
        <div className="rowmenu-peek">
          <div className="rowmenu-peek-title">
            <KindIcon kind={chat.kind} />
            <span className={chat.title ? "rowmenu-peek-name" : "rowmenu-peek-name nav-untitled"}>{name}</span>
          </div>
          <p className="rowmenu-peek-text">{peek === null ? "Reading the last reply." : peek || "No reply yet."}</p>
        </div>
        <div ref={list} className="rowmenu-list" role={step === "menu" ? "menu" : "group"} aria-label={`${name}: what to do`}>
          {body}
          {problem && (
            <p className="rowmenu-problem" role="alert">
              {problem}
            </p>
          )}
        </div>
    </MenuLayer>
  );
}
