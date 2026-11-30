// The words and rules of the Thinking control (P10-17): the levels a chat's
// model takes, their plain names, the level a choice gets on a model that
// does not take it, and the line under the menu. Kept apart from the screen
// and with no imports, so Node's own test runner runs it as it is
// (test/thinkingWords.test.ts, decision 0501). The server's rule is the same
// (internal/models/thinking.go, NearestLevel).

/** Every level, lowest first. Off asks for no thinking. */
export const levelOrder = ["off", "low", "medium", "high", "xhigh", "max"];

/** A chat with no choice of its own: the router's effort on Auto, the model's own way otherwise. */
export const thinkingAuto = "auto";

const names: Record<string, string> = {
  auto: "Auto",
  off: "Off",
  low: "Low",
  medium: "Medium",
  high: "High",
  xhigh: "Extra high",
  max: "Max",
};

function rank(level: string): number {
  return levelOrder.indexOf(level);
}

/** The levels kept lowest first, without repeats or names that are not levels. */
export function sortLevels(levels: readonly string[] | undefined): string[] {
  return levelOrder.filter((l) => (levels ?? []).includes(l));
}

/** A model that takes off and one level only: that level is named On. */
export function isBinary(levels: readonly string[]): boolean {
  return levels.length === 2 && levels[0] === "off";
}

/** A level's plain name among the levels the model takes: "Extra high", or "On" for a model that only turns thinking on and off. */
export function levelName(level: string, levels: readonly string[] = []): string {
  if (level !== "off" && level !== thinkingAuto && isBinary(levels) && levels.includes(level)) return "On";
  return names[level] ?? level;
}

/**
 * The level of levels nearest to want, as the server works it out: want
 * itself when the model takes it; off goes to the lowest level when there is
 * no off; a level goes to the nearest level that thinks, the lower one on a
 * tie, never to off. Empty when there are no levels.
 */
export function nearestLevel(levels: readonly string[], want: string): string {
  const r = rank(want);
  if (levels.length === 0 || r < 0) return "";
  if (levels.includes(want)) return want;
  if (want === "off") return levels[0];
  let best = "";
  let gap = 0;
  for (const l of levels) {
    if (l === "off") continue;
    const g = Math.abs(rank(l) - r);
    if (best === "" || g < gap || (g === gap && rank(l) < rank(best))) {
      best = l;
      gap = g;
    }
  }
  return best === "" ? "off" : best;
}

/** What the control is given: the chat's choice and the levels on offer. */
export type ThinkingView = {
  /** auto, or a level. */
  choice: string;
  /** The levels the model that will answer takes, lowest first; on Auto, every level the ladder's models take. */
  levels: string[];
  /** The chat is on Auto: the router picks each message's model. */
  onAuto: boolean;
};

/** The level a choice gets: auto stays auto; a level the model does not take becomes the nearest it does. */
export function appliedLevel(v: ThinkingView): string {
  if (v.choice === thinkingAuto) return thinkingAuto;
  return nearestLevel(v.levels, v.choice) || thinkingAuto;
}

/** The control's state, as the button and the phone's row show it: "Auto", "Medium", "On". */
export function thinkingState(v: ThinkingView): string {
  return levelName(appliedLevel(v), v.levels);
}

/** What each item of the menu says under its name. */
export function levelLine(level: string, onAuto: boolean): string {
  if (level === thinkingAuto) return onAuto ? "Auto picks the effort for each message." : "The model thinks as it does by default.";
  if (level === "off") return "No thinking: the quickest replies.";
  return "";
}

/** The line under the menu: what the choice does, and when the model does not take it, what it gets instead. */
export function thinkingFoot(v: ThinkingView, isNew: boolean): string {
  const applied = appliedLevel(v);
  if (v.choice !== thinkingAuto && applied !== v.choice) {
    return `This model does not take ${levelName(v.choice).toLowerCase()}, so it gets ${levelName(applied, v.levels).toLowerCase()}.`;
  }
  if (v.onAuto && v.choice !== thinkingAuto) return "On Auto, each message's model gets the nearest level it takes.";
  if (isNew) return "The new chat starts with the level you picked.";
  return "Used from your next message. More thinking takes longer and can cost more.";
}

/** The items of the menu: Auto, then the levels the model takes. */
export function thinkingItems(levels: readonly string[]): string[] {
  return [thinkingAuto, ...sortLevels(levels)];
}
