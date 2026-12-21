// The chat's menu (P10-15, the spec's section 4): one menu, the same rows on
// desktop and on a phone. New chat, Pin, Find in chat, Conversation
// outline, Share, Rename, Hand off, Add to project or Move, Archive, Debug
// file, which says what the file holds before it saves it (decision 1024),
// and Delete in the error colour, which asks first. chatMenuItems.ts says which
// rows a chat has. On desktop it is a panel under the title, or under the …
// at the header's right; on a phone a sheet (PhoneSheet.tsx), with the
// links to the chat this one continues from and the newest it continues in
// at its foot. Share and the project's choices open inside it. What is open
// is held in chatTools.ts. No mockup draws it: it follows the owner's
// screenshots of another app (November 29, 2026) in Keystone's own tokens,
// and is provisional. The look is chat-tools.css.

import { useCallback, useEffect, useRef, useState, type KeyboardEvent, type ReactNode, type RefObject } from "react";
import { Link, useNavigate } from "react-router";
import { ApiError, deleteChat, handOff, starChat } from "./api";
import { archiveChat, isArchived } from "./archiveCalls";
import { useAttached } from "./attached";
import { chatMenuItems, debugFileQuestion, debugFileURL, deleteQuestion, type ChatMenuItem } from "./chatMenuItems";
import { useChats } from "./chats";
import { openFind, setChatTools, useChatTools } from "./chatTools";
import { rowLabel } from "./composerSheet";
import { Icon } from "./Icon";
import { pickModel } from "./modelPicks";
import { Sheet, SheetRow, SheetScope } from "./PhoneSheet";
import { useChatProject } from "./projectStore";
import { ChatProjectChip } from "./Projects";
import { ShareControl } from "./ShareControl";
import { InView } from "./ViewGuard"; // P15-04
import { forget, isActive, useLive } from "./turns";
import "./chat-tools.css";

/** Hand off (P5-06): makes the new chat, picks for it the model this one would use next, and opens it. */
function useHandoff(id: string) {
  const { put, lost } = useChats();
  const navigate = useNavigate();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");

  async function handoff() {
    setBusy(true);
    setProblem("");
    try {
      const made = await handOff(id);
      put(made.chat.chat, true);
      // The new chat goes on with the model this one would use next: it is
      // sent with its first message, as a pick is.
      if (made.model) pickModel(made.chat.chat.id, made.model);
      navigate(`/chats/${made.chat.chat.id}`);
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") lost();
      else if (e instanceof ApiError && e.code === "incognito") setProblem("An incognito chat is not handed off.");
      else if (e instanceof ApiError && e.status === 400) setProblem("There is nothing in this chat to carry into a new one yet.");
      else setProblem("The chat could not be handed off. Check that the server is running.");
    } finally {
      setBusy(false);
    }
  }

  return { busy, problem, handoff };
}

/** The menu's rows for one chat, and Delete's question in their place once asked. */
function MenuRows({ id, phone }: { id: string; phone: boolean }) {
  const { chats, put, drop, lost } = useChats();
  const navigate = useNavigate();
  const chat = chats.find((c) => c.id === id);
  const a = useAttached(id, lost);
  const live = useLive(id);
  const project = useChatProject(id, lost);
  const { busy: handing, problem: handProblem, handoff } = useHandoff(id);
  const [asking, setAsking] = useState<"" | "delete" | "debug">("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const close = useCallback(() => setChatTools(id, { menu: "" }), [id]);

  const items = chatMenuItems({
    incognito: a?.incognito === true,
    archived: chat !== undefined && isArchived(chat),
    pinned: chat?.starred === true,
    inProject: project != null,
    busy: isActive(live) || handing,
  });

  async function act(work: () => Promise<void>, failed: string) {
    setBusy(true);
    setProblem("");
    try {
      await work();
      close();
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") lost();
      else if (e instanceof ApiError && e.status === 400 && e.said) setProblem(`${failed}: ${e.said}.`);
      else setProblem(`${failed}. Check that the server is running.`);
    } finally {
      setBusy(false);
    }
  }

  function choose(item: ChatMenuItem) {
    switch (item.id) {
      case "new":
        close();
        navigate("/");
        return;
      case "pin":
        void act(async () => put(await starChat(id, !chat?.starred)), chat?.starred ? "The chat was not unpinned" : "The chat was not pinned");
        return;
      case "find":
        openFind(id);
        return;
      case "outline":
        setChatTools(id, { menu: "", outline: true });
        return;
      case "rename":
        setChatTools(id, { menu: "", rename: true });
        return;
      case "handoff":
        void handoff();
        return;
      case "archive": {
        const archived = chat !== undefined && isArchived(chat);
        void act(async () => put(await archiveChat(id, !archived)), archived ? "The chat was not brought back" : "The chat was not archived");
        return;
      }
      case "debug":
        setProblem("");
        setAsking("debug");
        return;
      case "delete":
        setProblem("");
        setAsking("delete");
        return;
    }
  }

  function remove() {
    void act(async () => {
      await deleteChat(id);
      forget(id);
      drop(id);
      navigate("/");
    }, "The chat was not deleted");
  }

  if (asking === "debug") {
    // The file is the browser's to save: a link to the route, which answers
    // with a file and never a page (decision 1024).
    return (
      <div className="chat-menu-ask" role="alertdialog" aria-label="Save this chat's debug file">
        <p className="chat-menu-question">{debugFileQuestion}</p>
        <div className="chat-menu-answers">
          <a className="button" href={debugFileURL(id)} download onClick={close}>
            Save the file
          </a>
          <button type="button" className="button" onClick={() => setAsking("")}>
            Cancel
          </button>
        </div>
      </div>
    );
  }

  if (asking === "delete") {
    return (
      <div className="chat-menu-ask" role="alertdialog" aria-label="Delete this chat">
        <p className="chat-menu-question">{deleteQuestion}</p>
        {problem && (
          <p className="sheet-note" role="alert">
            {problem}
          </p>
        )}
        <div className="chat-menu-answers">
          <button type="button" className="button button-danger" disabled={busy} onClick={remove}>
            Delete
          </button>
          <button type="button" className="button" disabled={busy} onClick={() => setAsking("")}>
            Keep
          </button>
        </div>
      </div>
    );
  }

  const newest = a?.handoffs.at(-1);
  const more = (a?.handoffs.length ?? 0) - 1;
  const parentTitle = a?.parent ? a.parent.title || "an untitled chat" : "";
  const newestTitle = newest ? `${newest.title || "a new chat"}${more > 0 ? ` +${more}` : ""}` : "";
  const shown = problem || handProblem;
  return (
    <>
      {items.map((item) => {
        if (item.id === "share") return <ShareControl key={item.id} chatId={id} />;
        if (item.id === "project") return <InView key={item.id} id="projects"><ChatProjectChip chatId={id} /></InView>;
        return (
          <div key={item.id} className={item.danger ? "sheet-item is-danger" : "sheet-item"}>
            <SheetRow icon={item.icon} name={item.label} state={item.id === "handoff" && handing ? "Handing off…" : ""} disabled={item.disabled || (busy && (item.id === "pin" || item.id === "archive"))} title={item.title} onClick={() => choose(item)} />
          </div>
        );
      })}
      {shown && (
        <p className="sheet-note" role="alert">
          {shown}
        </p>
      )}
      {phone && a?.parent && (
        <div className="sheet-item chat-menu-link">
          <Link to={`/chats/${a.parent.id}`} className="sheet-row" aria-label={rowLabel("Continued from", parentTitle)} onClick={close}>
            <Icon name="handoff" size={20} />
            <span className="sheet-row-name">Continued from</span>
            <span className="sheet-row-state is-link">{parentTitle}</span>
          </Link>
        </div>
      )}
      {phone && newest && (
        <div className="sheet-item">
          <Link to={`/chats/${newest.id}`} className="sheet-row" aria-label={rowLabel("Continued in", newestTitle)} title={more > 0 ? `Handed off ${more + 1} times. This is the newest.` : undefined} onClick={close}>
            <Icon name="caret" size={20} />
            <span className="sheet-row-name">Continued in</span>
            <span className="sheet-row-state is-link">{newestTitle}</span>
          </Link>
        </div>
      )}
    </>
  );
}

const reachable = 'button:not(:disabled), a[href], input:not(:disabled)';

/**
 * The menu on desktop: a panel hanging from what opened it. A click outside
 * `within` (the opener and the panel), or Escape, closes it, and the focus
 * goes back to the opener; the arrow keys move between its rows.
 */
export function ChatMenuPanel({ id, within, opener, place = "start" }: { id: string; within: RefObject<HTMLElement | null>; opener: RefObject<HTMLElement | null>; place?: "start" | "end" }) {
  const box = useRef<HTMLDivElement>(null);
  const close = useCallback(() => setChatTools(id, { menu: "" }), [id]);

  useEffect(() => {
    box.current?.querySelector<HTMLElement>(reachable)?.focus();
    function down(e: MouseEvent) {
      if (within.current && !within.current.contains(e.target as Node)) close();
    }
    function key(e: globalThis.KeyboardEvent) {
      // A picker open inside the menu closes first, on its own Escape.
      if (e.key !== "Escape" || box.current?.querySelector(".sheet-row.is-open")) return;
      close();
      opener.current?.focus();
    }
    document.addEventListener("mousedown", down);
    document.addEventListener("keydown", key);
    return () => {
      document.removeEventListener("mousedown", down);
      document.removeEventListener("keydown", key);
    };
  }, [close, within, opener]);

  function keyDown(e: KeyboardEvent<HTMLDivElement>) {
    if ((e.key !== "ArrowDown" && e.key !== "ArrowUp") || (e.target as HTMLElement).tagName === "INPUT") return;
    const rows = Array.from(box.current?.querySelectorAll<HTMLElement>(reachable) ?? []).filter((x) => x.getClientRects().length > 0);
    if (rows.length === 0) return;
    const at = rows.indexOf(document.activeElement as HTMLElement);
    e.preventDefault();
    rows[e.key === "ArrowDown" ? (at + 1) % rows.length : (at - 1 + rows.length) % rows.length].focus();
  }

  return (
    <div className={place === "end" ? "menu chat-menu-panel is-end" : "menu chat-menu-panel"} role="dialog" aria-label="This chat" ref={box} onKeyDown={keyDown}>
      <SheetScope done={close}>
        <MenuRows id={id} phone={false} />
      </SheetScope>
    </div>
  );
}

/** At the top of an archived chat: what archiving did, and how it ends (P10-13's contract). */
export function ArchivedNote({ chatId }: { chatId: string }) {
  const { chats } = useChats();
  const chat = chats.find((c) => c.id === chatId);
  if (!chat || !isArchived(chat)) return null;
  return (
    <div className="archived-note" role="status">
      <Icon name="archive" size={16} />
      <span>
        <strong>Archived.</strong> This chat is out of Recents. A new message, or Unarchive in its menu, brings it back.
      </span>
    </div>
  );
}

/**
 * The … button at the header's right, on desktop and on a phone. On desktop
 * the panel hangs from it; on a phone it holds the sheet, which the title
 * opens too.
 */
export function ChatMoreButton({ id, phone }: { id: string; phone: boolean }) {
  const tools = useChatTools(id);
  const wrap = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const close = useCallback(() => setChatTools(id, { menu: "" }), [id]);
  const open = phone ? tools.menu !== "" : tools.menu === "more";
  let panel: ReactNode = null;
  if (phone) {
    panel = (
      <Sheet open={open} label="This chat" onClose={close} opener={button}>
        {open && <MenuRows id={id} phone />}
      </Sheet>
    );
  } else if (open) {
    panel = <ChatMenuPanel id={id} within={wrap} opener={button} place="end" />;
  }
  return (
    <div className="chat-menu chat-more" ref={wrap}>
      <button
        ref={button}
        type="button"
        className="icon-button chat-menu-button"
        aria-label="This chat's menu"
        title="New chat, pin, find, outline, share, rename, hand off, project, archive, debug file, delete"
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => setChatTools(id, { menu: open ? "" : "more" })}
      >
        <Icon name="more" size={22} />
      </button>
      {panel}
    </div>
  );
}
