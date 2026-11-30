// The Thinking control (P10-17): how hard the chat's model is asked to
// think, beside the model picker in the composer, and a "Thinking" row of
// the phone's + sheet (decision 0590), whose levels open in the sheet. It
// shows only the levels the model the picker shows takes (its registry
// entry's own or its adapter's default, from the model route); on Auto,
// every level the ladder's models take. A model with none hides it. For a
// chat it reads and writes the chat's thinking route; the new chat screen
// has no chat yet, so its pick is kept here and applied to the chat its
// first message makes (applyNewChatThinking), as the style picker's is.
// The words are thinkingWords.ts, the calls thinkingCalls.ts. There is no
// mockup: it is drawn like the style picker, and is provisional.

import { useCallback, useEffect, useRef, useState, useSyncExternalStore, type KeyboardEvent } from "react";
import { ApiError, type ModelChoice } from "./api";
import { useChats } from "./chats";
import { Icon } from "./Icon";
import { newChatKey, shownModel, showsAuto, usePickEntry } from "./modelPicks";
import { SheetRow, useSheet } from "./PhoneSheet";
import { chatThinking, chooseChatThinking } from "./thinkingCalls";
import { appliedLevel, levelLine, levelName, sortLevels, thinkingAuto, thinkingFoot, thinkingItems, thinkingState, type ThinkingView } from "./thinkingWords";
import { isActive, useLive } from "./turns";
import "./model-picker.css";
import "./thinking.css";

// The new chat screen's pick, for each person, until the first message
// makes the chat.
const pickForNew = new Map<string, string>();
const listeners = new Set<() => void>();
let version = 0;

function tell() {
  version++;
  for (const l of listeners) l();
}

function subscribe(fn: () => void): () => void {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

/**
 * Gives the chat the new chat screen's first message made the level picked
 * there, and forgets the pick. A pick that cannot be applied leaves the chat
 * on Auto, as every chat starts.
 */
export async function applyNewChatThinking(personId: string, chatId: string): Promise<void> {
  const level = pickForNew.get(personId);
  if (level === undefined) return;
  pickForNew.delete(personId);
  tell();
  await chooseChatThinking(chatId, level).catch(() => undefined);
}

/** The levels on offer: the shown model's, or on Auto every level the ladder's models take. */
function levelsOf(choice: ModelChoice | undefined, onAuto: boolean, model: { thinking_levels?: string[] } | undefined): string[] {
  if (!choice) return [];
  return sortLevels(onAuto ? choice.auto_thinking_levels : model?.thinking_levels);
}

/** The Thinking control, for a chat or for the new chat screen. It shows nothing for a model with no levels. */
export function ThinkingPicker(props: { chatId: string; initial?: ModelChoice } | { newChatFor: string }) {
  const isNew = "newChatFor" in props;
  const chatId = isNew ? "" : props.chatId;
  const personId = isNew ? props.newChatFor : "";
  const key = isNew ? newChatKey(personId) : chatId;
  const { lost } = useChats();
  useSyncExternalStore(subscribe, () => version);
  const sheet = useSheet();
  const entry = usePickEntry(key); // the model picker's state: what will answer (modelPicks.ts)
  const live = useLive(isNew ? undefined : chatId);
  const active = isActive(live);
  const [stored, setStored] = useState(thinkingAuto);
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const wrap = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const menu = useRef<HTMLDivElement>(null);

  const read = useCallback(async () => {
    if (isNew) return;
    try {
      setStored((await chatThinking(chatId)).thinking);
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") lost();
      // What is on the screen stays.
    }
  }, [isNew, chatId, lost]);

  useEffect(() => {
    if (!active) void read();
  }, [active, read]);

  // A click outside, or Escape, closes the menu. In a sheet, the sheet does.
  useEffect(() => {
    if (!open || sheet) return;
    function down(e: MouseEvent) {
      if (wrap.current && !wrap.current.contains(e.target as Node)) setOpen(false);
    }
    function escape(e: globalThis.KeyboardEvent) {
      if (e.key === "Escape") {
        setOpen(false);
        trigger.current?.focus();
      }
    }
    document.addEventListener("mousedown", down);
    document.addEventListener("keydown", escape);
    return () => {
      document.removeEventListener("mousedown", down);
      document.removeEventListener("keydown", escape);
    };
  }, [open, sheet]);

  // The menu opens on the level in use.
  useEffect(() => {
    if (!open) return;
    const items = Array.from(menu.current?.querySelectorAll<HTMLButtonElement>('[role="menuitemradio"]:not(:disabled)') ?? []);
    (items.find((b) => b.getAttribute("aria-checked") === "true") ?? items[0])?.focus();
  }, [open]);

  const choice = entry?.choice ?? (isNew ? undefined : props.initial);
  const onAuto = showsAuto(choice, entry?.pick);
  const levels = levelsOf(choice, onAuto, shownModel(choice, entry?.pick));
  if (levels.length === 0) return null;

  const current = isNew ? (pickForNew.get(personId) ?? thinkingAuto) : stored;
  const view: ThinkingView = { choice: current, levels, onAuto };
  const applied = appliedLevel(view);
  const state = thinkingState(view);
  const foot = thinkingFoot(view, isNew && current !== thinkingAuto);

  function close() {
    setOpen(false);
    trigger.current?.focus();
    sheet?.done();
  }

  async function choose(level: string) {
    setProblem("");
    if (isNew) {
      if (level === thinkingAuto) pickForNew.delete(personId);
      else pickForNew.set(personId, level);
      tell();
      close();
      return;
    }
    if (level === current) {
      close();
      return;
    }
    setBusy(true);
    try {
      setStored((await chooseChatThinking(chatId, level)).thinking);
      close();
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") lost();
      else setProblem("The thinking level could not be changed. Check that the server is running.");
    } finally {
      setBusy(false);
    }
  }

  function toggle() {
    if (!open) void read();
    setOpen((o) => !o);
  }

  function menuKey(e: KeyboardEvent<HTMLDivElement>) {
    const items = Array.from(menu.current?.querySelectorAll<HTMLButtonElement>('[role="menuitemradio"]:not(:disabled)') ?? []);
    if (items.length === 0) return;
    const at = items.indexOf(document.activeElement as HTMLButtonElement);
    let next = -1;
    if (e.key === "ArrowDown") next = (at + 1) % items.length;
    else if (e.key === "ArrowUp") next = (at - 1 + items.length) % items.length;
    else if (e.key === "Home") next = 0;
    else if (e.key === "End") next = items.length - 1;
    else if (e.key === "Tab") setOpen(false);
    if (next >= 0) {
      e.preventDefault();
      items[next].focus();
    }
  }

  const heading = isNew ? "Thinking for the new chat" : "Thinking for this chat";
  const title = `How hard the model thinks: ${state}`;
  return (
    <div className={sheet ? "thinking-picker sheet-item" : "thinking-picker"} ref={wrap}>
      {sheet ? (
        // In the phone's + sheet it is a row, and its levels open under it (decision 0590).
        <SheetRow ref={trigger} icon="thinking" name="Thinking" state={state} expanded={open} title={title} onClick={toggle} />
      ) : (
        <button type="button" ref={trigger} className="model-button thinking-button" aria-haspopup="menu" aria-expanded={open} aria-label={`Thinking: ${state}. Pick how hard the model thinks`} title={title} onClick={toggle}>
          <Icon name="thinking" size={16} />
          <span className="thinking-button-label">{state}</span>
        </button>
      )}
      {open && (
        <div className="model-menu thinking-menu" role="menu" aria-label={heading} ref={menu} onKeyDown={menuKey}>
          <p className="model-menu-head">{heading}</p>
          {thinkingItems(levels).map((level) => {
            const on = level === applied;
            const line = levelLine(level, onAuto);
            return (
              <button key={level} type="button" role="menuitemradio" aria-checked={on} className={on ? "model-item is-current" : "model-item"} disabled={busy || active} onClick={() => void choose(level)}>
                <span className="model-item-check">{on && <Icon name="check" size={16} />}</span>
                <span className="model-item-text">
                  <span className="model-item-label">{levelName(level, levels)}</span>
                  {line && <span className="model-item-why">{line}</span>}
                </span>
              </button>
            );
          })}
          {active && <p className="model-menu-note">A reply is being written. Pick a level when it ends.</p>}
          {problem && (
            <p className="model-menu-note thinking-problem" role="alert">
              {problem}
            </p>
          )}
          <p className="model-menu-note">{foot}</p>
        </div>
      )}
    </div>
  );
}
