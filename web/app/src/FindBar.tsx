// Find in chat (P10-15): a bar under the header with a box, the count, up
// and down, and a close button. The matches are lit in the messages with
// the browser's highlight API (CSS.highlights), so the messages' own markup
// is never touched: each drawn message (its data-item) is walked, the text
// of the pieces it is drawn in joined, and chatFind.ts's findIn says where
// the words are. Buttons and the actions under a message are not searched,
// nor a step that is closed, since it is not drawn. Ctrl+F or Cmd+F opens it
// while a chat is open, unless the person's interface.find_shortcut is off;
// a second press while its box has the focus is the browser's own find. No
// mockup draws it; it is provisional. The look is chat-tools.css.

import { useEffect, useRef, useState, type KeyboardEvent, type RefObject } from "react";
import { listSettings } from "./api";
import { countWords, findIn, foldQuery, isFindKey, keep, step } from "./chatFind";
import { openFind, setChatTools, useChatTools } from "./chatTools";
import type { Item } from "./Conversation";
import { Icon } from "./Icon";
import "./chat-tools.css";

// interface.find_shortcut, read once a page; on until it is read.
let shortcut = true;
let asked = false;

function readShortcut() {
  if (asked) return;
  asked = true;
  listSettings().then(
    ({ settings }) => {
      shortcut = settings.find((s) => s.key === "interface.find_shortcut")?.value !== "false";
    },
    () => {
      // The default stands.
    },
  );
}

const unsearched = "button, svg, style, script, .reply-actions, .said-actions, .offscreen, [aria-hidden='true']";

/** Every match of the query in the drawn messages under root, in reading order, as ranges. */
function rangesFor(root: HTMLElement, query: string): Range[] {
  if (foldQuery(query) === "") return [];
  const out: Range[] = [];
  for (const item of Array.from(root.querySelectorAll<HTMLElement>("[data-item]"))) {
    const nodes: Text[] = [];
    const starts: number[] = [];
    let text = "";
    const walk = document.createTreeWalker(item, NodeFilter.SHOW_TEXT, {
      acceptNode: (n) => (n.parentElement?.closest(unsearched) ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT),
    });
    for (let n = walk.nextNode(); n; n = walk.nextNode()) {
      nodes.push(n as Text);
      starts.push(text.length);
      text += n.nodeValue ?? "";
    }
    for (const m of findIn(text, query)) {
      const a = place(nodes, starts, m.start, false);
      const b = place(nodes, starts, m.end, true);
      if (!a || !b) continue;
      const r = document.createRange();
      r.setStart(a.node, a.offset);
      r.setEnd(b.node, b.offset);
      out.push(r);
    }
  }
  return out;
}

/** The text node and offset of a place in the joined text. An end is put at the close of the node it ends in, a start at the opening of the next. */
function place(nodes: Text[], starts: number[], at: number, end: boolean): { node: Text; offset: number } | undefined {
  for (let i = 0; i < nodes.length; i++) {
    const from = starts[i];
    const to = from + (nodes[i].nodeValue?.length ?? 0);
    if (end ? at > from && at <= to : at >= from && at < to) return { node: nodes[i], offset: at - from };
  }
  return undefined;
}

const lit = typeof CSS !== "undefined" && "highlights" in CSS && typeof Highlight !== "undefined";

function paint(all: Range[], current: number) {
  if (!lit) return;
  CSS.highlights.set("find-match", new Highlight(...all));
  if (all[current]) CSS.highlights.set("find-current", new Highlight(all[current]));
  else CSS.highlights.delete("find-current");
}

function unpaint() {
  if (!lit) return;
  CSS.highlights.delete("find-match");
  CSS.highlights.delete("find-current");
}

/** Brings a match into view, a third of the way down the conversation, if it is not in view. */
function reveal(scroller: HTMLElement, r: Range) {
  const at = r.getBoundingClientRect();
  const box = scroller.getBoundingClientRect();
  const room = Math.min(140, box.height / 4);
  if (at.top >= box.top + room && at.bottom <= box.bottom - room) return;
  const still = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  scroller.scrollBy({ top: at.top - box.top - box.height / 3, behavior: still ? "auto" : "smooth" });
}

export function FindBar({ chatId, scroller, items }: { chatId: string; scroller: RefObject<HTMLDivElement | null>; items: Item[] }) {
  const tools = useChatTools(chatId);
  const [query, setQuery] = useState("");
  const [current, setCurrent] = useState(-1);
  const [total, setTotal] = useState(0);
  const [version, setVersion] = useState(0);
  const ranges = useRef<Range[]>([]);
  const move = useRef(false); // the next paint brings the current match into view
  const box = useRef<HTMLInputElement>(null);
  const open = tools.find;

  // Ctrl+F or Cmd+F while the chat is open. A press while the box has the
  // focus is left to the browser.
  useEffect(() => {
    readShortcut();
    function key(e: globalThis.KeyboardEvent) {
      if (!shortcut || !isFindKey(e) || document.activeElement === box.current) return;
      e.preventDefault();
      openFind(chatId);
    }
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, [chatId]);

  // Opened, or asked again: the focus goes to the box, its words chosen.
  useEffect(() => {
    if (!open) return;
    box.current?.focus();
    box.current?.select();
  }, [open, tools.findFocus]);

  // The matches, found again when the words change or the conversation does.
  useEffect(() => {
    if (!open || !scroller.current) {
      ranges.current = [];
      setTotal(0);
      return;
    }
    const found = rangesFor(scroller.current, query);
    ranges.current = found;
    setTotal(found.length);
    setCurrent((c) => keep(c, found.length));
    setVersion((v) => v + 1);
  }, [open, query, items, scroller]);

  // Lit, with the current one in the accent; taken off when the bar closes.
  useEffect(() => {
    if (!open) {
      unpaint();
      return;
    }
    paint(ranges.current, current);
    const r = ranges.current[current];
    if (move.current && r && scroller.current) reveal(scroller.current, r);
    move.current = false;
  }, [open, current, version, scroller]);

  useEffect(() => unpaint, []);

  if (!open) return null;

  function go(by: 1 | -1) {
    move.current = true;
    setCurrent((c) => step(c, ranges.current.length, by));
  }

  function close() {
    setChatTools(chatId, { find: false });
  }

  function keyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === "Enter") {
      e.preventDefault();
      go(e.shiftKey ? -1 : 1);
    } else if (e.key === "Escape") {
      e.preventDefault();
      close();
    }
  }

  const words = countWords(current, total, query);
  return (
    <div className="find-bar" role="search" aria-label="Find in chat">
      <Icon name="search" size={18} />
      <label className="offscreen" htmlFor="find-in-chat">
        Find in chat
      </label>
      <input
        id="find-in-chat"
        ref={box}
        className="find-box"
        type="search"
        placeholder="Find in chat"
        autoComplete="off"
        spellCheck={false}
        enterKeyHint="search"
        value={query}
        onChange={(e) => {
          move.current = true;
          setCurrent(-1);
          setQuery(e.target.value);
        }}
        onKeyDown={keyDown}
      />
      <span className={total === 0 && words !== "" ? "find-count is-none" : "find-count"} role="status" aria-live="polite">
        {words}
      </span>
      <button type="button" className="icon-button find-step" aria-label="Previous match" title="Previous match (Shift+Enter)" disabled={total === 0} onClick={() => go(-1)}>
        <Icon name="up" size={18} />
      </button>
      <button type="button" className="icon-button find-step" aria-label="Next match" title="Next match (Enter)" disabled={total === 0} onClick={() => go(1)}>
        <Icon name="chevron" size={18} />
      </button>
      <button type="button" className="icon-button find-step" aria-label="Close find" title="Close (Escape)" onClick={close}>
        <Icon name="close" size={18} />
      </button>
    </div>
  );
}
