import { useEffect, useRef, useState, type FormEvent } from "react";
import { ApiError, renameChat } from "./api";
import { ChatMenuPanel } from "./ChatMenu";
import { titleOf, useChats } from "./chats";
import { setChatTools, useChatTools } from "./chatTools";
import { Icon } from "./Icon";
import { useChatProject } from "./projectStore";

/** On a phone, the line under the title: the project the chat is in, if any (P10-07). */
function TitleProject({ id }: { id: string }) {
  const { lost } = useChats();
  const project = useChatProject(id, lost);
  if (!project) return null;
  return <span className="title-sub">{project.name}</span>;
}

/**
 * The chat's title in the header. It opens the chat's menu (ChatMenu.tsx,
 * P10-15): on desktop as a panel under it, on a phone (phone) as the sheet
 * the … button holds. The menu's Rename turns it into a box. On a phone it
 * is a pill floating in the middle of the header, with the chat's project
 * in small quiet text under it (P10-07). A pinned chat (starred, to the
 * API) wears the pin.
 */
export function ChatTitle({ id, phone = false }: { id: string; phone?: boolean }) {
  const { chats, put, lost } = useChats();
  const chat = chats.find((c) => c.id === id);
  const tools = useChatTools(id);
  const [draft, setDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const wrap = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const renaming = tools.rename;

  // Another chat was opened: what it says starts empty.
  useEffect(() => setProblem(""), [id]);

  // The menu's Rename: the box starts with the title.
  useEffect(() => {
    if (renaming) {
      setDraft(chat?.title ?? "");
      setProblem("");
    }
    // Only when the box opens, not each time the title changes under it.
  }, [renaming]);

  // A click outside the box, or Escape, puts the title back.
  useEffect(() => {
    if (!renaming) return;
    function down(e: MouseEvent) {
      if (wrap.current && !wrap.current.contains(e.target as Node)) setChatTools(id, { rename: false });
    }
    function key(e: KeyboardEvent) {
      if (e.key === "Escape") setChatTools(id, { rename: false });
    }
    document.addEventListener("mousedown", down);
    document.addEventListener("keydown", key);
    return () => {
      document.removeEventListener("mousedown", down);
      document.removeEventListener("keydown", key);
    };
  }, [renaming, id]);

  if (!chat) return <span className={phone ? "header-title float-pill float-title" : "header-title"}>Chat</span>;

  async function rename(e: FormEvent) {
    e.preventDefault();
    const title = draft.trim();
    if (title === "" || title === chat!.title) {
      setChatTools(id, { rename: false });
      return;
    }
    setBusy(true);
    setProblem("");
    try {
      put(await renameChat(id, title));
      setChatTools(id, { rename: false });
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") lost();
      else if (e instanceof ApiError && e.status === 400 && e.said) setProblem(`The chat was not renamed: ${e.said}.`);
      else setProblem("The chat was not renamed.");
    } finally {
      setBusy(false);
    }
  }

  if (renaming) {
    return (
      <div className="title-wrap" ref={wrap}>
        <form className="rename-form" onSubmit={rename}>
          <label className="offscreen" htmlFor="chat-title">
            The chat's title
          </label>
          <input id="chat-title" className="input" value={draft} autoFocus disabled={busy} onChange={(e) => setDraft(e.target.value)} onFocus={(e) => e.target.select()} />
          <button type="submit" className="button button-primary" disabled={busy}>
            Save
          </button>
          <button type="button" className="button" disabled={busy} onClick={() => setChatTools(id, { rename: false })}>
            Cancel
          </button>
        </form>
        {problem && (
          <span className="header-note" role="alert">
            {problem}
          </span>
        )}
      </div>
    );
  }

  const open = phone ? tools.menu !== "" : tools.menu === "title";
  const toggle = () => setChatTools(id, { menu: open ? "" : "title" });
  const pin = chat.starred && (
    <span className="star-mark" title="Pinned">
      <Icon name="pin" size={phone ? 12 : 14} />
    </span>
  );
  return (
    <div className="title-wrap" ref={wrap}>
      {phone ? (
        <button ref={button} type="button" className="title-button float-pill title-pill" aria-haspopup="dialog" aria-expanded={open} onClick={toggle}>
          <span className="title-line">
            {pin}
            <span className="title-text">{titleOf(chat)}</span>
          </span>
          <TitleProject id={id} />
        </button>
      ) : (
        <button ref={button} type="button" className="title-button" aria-haspopup="dialog" aria-expanded={open} onClick={toggle}>
          {pin}
          <span className="title-text">{titleOf(chat)}</span>
          <Icon name="chevron" size={16} />
        </button>
      )}
      {!phone && open && <ChatMenuPanel id={id} within={wrap} opener={button} />}
    </div>
  );
}
