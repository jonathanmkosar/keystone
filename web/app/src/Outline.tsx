// The conversation outline (P10-15): every message of the chat as a row,
// with who wrote it (the first letter of the person's first name, or
// Keystone's mark), its first line and its time; a search box, "Words from
// a message", narrows the rows; a tap scrolls to the message and lights it
// for a moment. A side panel beside the conversation on desktop, a sheet on
// a phone. chatOutline.ts holds the rules. No mockup draws it: it follows
// the owner's screenshots of another app (November 29, 2026) in Keystone's
// own tokens, and is provisional. The look is chat-tools.css.

import { useEffect, useMemo, useRef, useState } from "react";
import { findIn, holds } from "./chatFind";
import { letterOf, lineFor, narrow, outlineEntries, timeWords } from "./chatOutline";
import { leaveSheets, setChatTools, showItem, useChatTools } from "./chatTools";
import type { Item } from "./Conversation";
import { Icon } from "./Icon";
import { Mark } from "./Mark";
import { mayTakeFocus, Sheet, useNarrow } from "./PhoneSheet";
import "./chat-tools.css";

export function Outline({ chatId, items, name }: { chatId: string; items: Item[]; name: string }) {
  const tools = useChatTools(chatId);
  const phone = useNarrow();
  const [words, setWords] = useState("");
  const nobody = useRef<HTMLElement>(null);
  const box = useRef<HTMLInputElement>(null);
  const open = tools.outline;
  // On desktop the search box takes the focus as the panel opens; a phone's
  // sheet starts on its close button, so no keyboard rises over it.
  useEffect(() => {
    if (open && mayTakeFocus()) box.current?.focus();
  }, [open]);
  // On a phone the outline and the chat's menu are sheets over the whole
  // screen, so they close with the chat's screen (P10-05).
  useEffect(() => {
    if (phone) return () => leaveSheets(chatId);
  }, [phone, chatId]);
  const entries = useMemo(() => outlineEntries(items), [items]);
  const shown = useMemo(() => narrow(entries, (text) => holds(text, words)), [entries, words]);
  const close = () => setChatTools(chatId, { outline: false });
  const letter = letterOf(name);
  const now = new Date();

  function pick(key: string) {
    if (phone) close();
    showItem(key);
  }

  const body = (
    <>
      <div className="outline-head">
        <div className="outline-top">
          <h2 className="outline-title">Conversation outline</h2>
          <button type="button" className="icon-button outline-close" aria-label="Close the outline" title="Close" onClick={close}>
            <Icon name="close" size={20} />
          </button>
        </div>
        <label className="outline-search">
          <Icon name="search" size={16} />
          <span className="offscreen">Words from a message</span>
          <input ref={box} className="outline-box" type="search" placeholder="Words from a message" autoComplete="off" spellCheck={false} value={words} onChange={(e) => setWords(e.target.value)} />
        </label>
      </div>
      {entries.length === 0 ? (
        <p className="outline-empty">Nothing has been said in this chat yet.</p>
      ) : shown.length === 0 ? (
        <p className="outline-empty">No message has those words.</p>
      ) : (
        <ul className="outline-list">
          {shown.map((e) => (
            <li key={e.key}>
              <button type="button" className="outline-row" onClick={() => pick(e.key)}>
                <span className={e.who === "you" ? "outline-mark is-you" : "outline-mark"} aria-hidden="true">
                  {e.who === "you" ? letter : <Mark size={22} />}
                </span>
                <span className="outline-text">
                  <span className="outline-meta">
                    <span className="outline-who">{e.who === "you" ? "You" : "Keystone"}</span>
                    <span className="outline-time">{timeWords(e.at, now)}</span>
                  </span>
                  <span className="outline-line">{lineFor(e.text, findIn(e.text, words)[0])}</span>
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </>
  );

  if (phone) {
    return (
      <Sheet open={tools.outline} label="Conversation outline" onClose={close} opener={nobody}>
        {tools.outline && <div className="outline is-sheet">{body}</div>}
      </Sheet>
    );
  }
  if (!tools.outline) return null;
  return (
    <aside className="outline outline-panel" aria-label="Conversation outline">
      {body}
    </aside>
  );
}
