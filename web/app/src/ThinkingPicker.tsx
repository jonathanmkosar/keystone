// Thinking (P10-17): how hard the chat's model is asked to think. Since
// P10-19 it is not a control of its own: its levels are the lower part of
// the model menu (ModelPicker.tsx), under the models, as one chip, on a
// computer and in the phone's model sheet alike (the owner's choice,
// November 30, 2026). This file keeps its state and draws that part.
// It shows only the levels the model the picker shows takes (its registry
// entry's own or its adapter's default, from the model route); on Auto,
// every level the ladder's models take. A model with none shows no part.
// For a chat it reads and writes the chat's thinking route; the new chat
// screen has no chat yet, so its pick is kept here and applied to the chat
// its first message makes (applyNewChatThinking), as the style picker's is.
// The words are thinkingWords.ts, the calls thinkingCalls.ts.

import { useCallback, useEffect, useState, useSyncExternalStore } from "react";
import { ApiError, type ModelChoice } from "./api";
import { useChats } from "./chats";
import { Icon } from "./Icon";
import { newChatKey, shownModel, showsAuto, usePickEntry } from "./modelPicks";
import { chatThinking, chooseChatThinking } from "./thinkingCalls";
import { appliedLevel, levelLine, levelName, sortLevels, thinkingAuto, thinkingFoot, thinkingItems, thinkingState, type ThinkingView } from "./thinkingWords";
import { isActive, useLive } from "./turns";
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

/** What the model menu needs of thinking. levels is empty for a model that takes none. */
export type Thinking = {
  levels: string[];
  onAuto: boolean;
  /** The level the model gets: auto, or a level it takes. */
  applied: string;
  /** Its plain name: "Auto", "Medium", "On". */
  state: string;
  foot: string;
  busy: boolean;
  /** A reply is being written: no level may be picked until it ends. */
  active: boolean;
  problem: string;
  choose: (level: string) => Promise<void>;
  /** Reads the chat's level again, as the menu opens. */
  read: () => Promise<void>;
};

/** The chat's thinking, for a chat or for the new chat screen. Called by the model picker before it returns anything. */
export function useThinking(props: { chatId: string; initial?: ModelChoice } | { newChatFor: string }): Thinking {
  const isNew = "newChatFor" in props;
  const chatId = isNew ? "" : props.chatId;
  const personId = isNew ? props.newChatFor : "";
  const key = isNew ? newChatKey(personId) : chatId;
  const { lost } = useChats();
  useSyncExternalStore(subscribe, () => version);
  const entry = usePickEntry(key); // the model picker's state: what will answer (modelPicks.ts)
  const live = useLive(isNew ? undefined : chatId);
  const active = isActive(live);
  const [stored, setStored] = useState(thinkingAuto);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");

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

  const choice = entry?.choice ?? (isNew ? undefined : props.initial);
  const onAuto = showsAuto(choice, entry?.pick);
  const levels = levelsOf(choice, onAuto, shownModel(choice, entry?.pick));
  const current = isNew ? (pickForNew.get(personId) ?? thinkingAuto) : stored;
  const view: ThinkingView = { choice: current, levels, onAuto };

  async function choose(level: string) {
    setProblem("");
    if (isNew) {
      if (level === thinkingAuto) pickForNew.delete(personId);
      else pickForNew.set(personId, level);
      tell();
      return;
    }
    if (level === current) return;
    setBusy(true);
    try {
      setStored((await chooseChatThinking(chatId, level)).thinking);
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") lost();
      else setProblem("The thinking level could not be changed. Check that the server is running.");
    } finally {
      setBusy(false);
    }
  }

  return {
    levels,
    onAuto,
    applied: appliedLevel(view),
    state: thinkingState(view),
    foot: thinkingFoot(view, isNew && current !== thinkingAuto),
    busy,
    active,
    problem,
    choose,
    read,
  };
}

/**
 * The thinking part of the model menu: a heading and Auto and each level as
 * menu radio items, under the models. Picking a level keeps the menu open,
 * so the person sees it taken; picking a model closes it.
 */
export function ThinkingSection({ thinking: t }: { thinking: Thinking }) {
  if (t.levels.length === 0) return null;
  return (
    <div className="thinking-part" role="group" aria-label="Thinking">
      <p className="model-menu-head thinking-head">
        <Icon name="thinking" size={14} />
        Thinking
      </p>
      {thinkingItems(t.levels).map((level) => {
        const on = level === t.applied;
        const line = levelLine(level, t.onAuto);
        return (
          <button key={level} type="button" role="menuitemradio" aria-checked={on} className={on ? "model-item thinking-item is-current" : "model-item thinking-item"} disabled={t.busy || t.active} onClick={() => void t.choose(level)}>
            <span className="model-item-check">{on && <Icon name="check" size={16} />}</span>
            <span className="model-item-text">
              <span className="model-item-label">{levelName(level, t.levels)}</span>
              {line && <span className="model-item-why">{line}</span>}
            </span>
          </button>
        );
      })}
      {t.active && <p className="model-menu-note">A reply is being written. Pick a level when it ends.</p>}
      {t.problem && (
        <p className="model-menu-note thinking-problem" role="alert">
          {t.problem}
        </p>
      )}
      <p className="model-menu-note">{t.foot}</p>
    </div>
  );
}
