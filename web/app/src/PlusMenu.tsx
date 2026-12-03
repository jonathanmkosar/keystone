// The composer's + on a wide screen (the owner's canvas, "Composer on a
// wide screen", December 2026; decision 1012): one round button, and a menu
// hanging from it that holds everything that used to be a button of its own
// in the composer's row. Each control in it draws itself as a row, as it
// does in the phone's + sheet (PhoneSheet.tsx), and its own picker opens
// under its row while the other rows step aside.
//
// The menu stays in the page while it is closed, hidden, so the controls in
// it keep what they have read and the file picker's box outlives the press
// that opened it. The look is composer-pill.css.

import { useCallback, useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { menuOpensUp } from "./composerSheet";
import { Icon } from "./Icon";
import { reachable, SheetScope } from "./PhoneSheet";

const gap = 10; // between the + and its menu, as composer-pill.css draws it
const edge = 12; // the least room kept between the menu and the window's edge

export function PlusMenu({ children }: { children: ReactNode }) {
  const [open, setOpen] = useState(false);
  const [up, setUp] = useState(false);
  const wrap = useRef<HTMLDivElement>(null);
  const plus = useRef<HTMLButtonElement>(null);
  const box = useRef<HTMLDivElement>(null);
  const close = useCallback(() => setOpen(false), []);

  // It hangs under the + where the window has the room, and over it where
  // it has not: the new chat's composer is mid-screen, a chat's is at the
  // foot. It is never taller than the side it opens on; a picker that needs
  // more scrolls inside it. Set through the element, which the content
  // security policy allows.
  useLayoutEffect(() => {
    const el = box.current;
    const at = plus.current?.getBoundingClientRect();
    if (!open || !el || !at) return;
    const above = at.top;
    const below = window.innerHeight - at.bottom;
    const over = menuOpensUp(above, below, el.scrollHeight + gap + edge);
    el.style.setProperty("--room", `${Math.max(0, (over ? above : below) - gap - edge)}px`);
    setUp(over);
  }, [open]);

  // Opened, the focus goes to its first row. A press outside closes it, and
  // so does Escape, which puts the focus back on the +; a picker open
  // inside the menu closes first, on its own Escape.
  useEffect(() => {
    if (!open) return;
    reachable(box.current)[0]?.focus();
    function down(e: MouseEvent) {
      if (wrap.current && !wrap.current.contains(e.target as Node)) close();
    }
    function key(e: globalThis.KeyboardEvent) {
      if (e.key !== "Escape" || box.current?.querySelector(".sheet-row.is-open")) return;
      close();
      plus.current?.focus();
    }
    document.addEventListener("mousedown", down);
    document.addEventListener("keydown", key);
    return () => {
      document.removeEventListener("mousedown", down);
      document.removeEventListener("keydown", key);
    };
  }, [open, close]);

  // The arrow keys move between the rows that can be reached.
  function keyDown(e: KeyboardEvent<HTMLDivElement>) {
    if ((e.key !== "ArrowDown" && e.key !== "ArrowUp") || (e.target as HTMLElement).tagName === "INPUT") return;
    const rows = reachable(box.current);
    if (rows.length === 0) return;
    const at = rows.indexOf(document.activeElement as HTMLElement);
    e.preventDefault();
    rows[e.key === "ArrowDown" ? (at + 1) % rows.length : (at - 1 + rows.length) % rows.length].focus();
  }

  return (
    <div className="plus-wrap" ref={wrap}>
      <button ref={plus} type="button" className="plus-button" aria-label="Add files, chats and tools" aria-haspopup="dialog" aria-expanded={open} title="Add files, chats and tools" onClick={() => setOpen((o) => !o)}>
        <Icon name="plus" size={20} />
      </button>
      <div className={up ? "plus-menu is-up" : "plus-menu"} role="dialog" aria-label="Add to your message" hidden={!open} ref={box} onKeyDown={keyDown}>
        <p className="plus-menu-head">Add to your message</p>
        <SheetScope done={close}>{children}</SheetScope>
      </div>
    </div>
  );
}
