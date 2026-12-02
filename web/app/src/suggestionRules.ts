// The new chat screen's suggestions (P10-21): what the page works out for
// itself. The server picks the suggestions and says what each does
// (GET /api/v1/suggestions, docs/architecture/suggestions.md); the page
// reads the answer, leaves out what it does not understand, shows none in
// an incognito new chat, and turns an action into where to go. Nothing
// here touches the page or the network, so it is tested as it is.

export type SuggestionKind = "needs_you" | "run" | "continue" | "standing";
export type SuggestionSource = "connector" | "schedule" | "chat" | "research" | "wiki";

export type SuggestionAction =
  | { type: "open"; to: string }
  | { type: "run_schedule"; schedule_id: string }
  | { type: "open_chat"; chat_id: string }
  | { type: "compose"; text: string }
  | { type: "research" };

/** One quick button, as the server sends it. */
export type Suggestion = {
  kind: SuggestionKind;
  source: SuggestionSource;
  /** The button's words, already cut to fit one pill. */
  label: string;
  /** The whole of it in a sentence, for the tooltip. */
  says: string;
  action: SuggestionAction;
};

const kinds: readonly string[] = ["needs_you", "run", "continue", "standing"];
const sources: readonly string[] = ["connector", "schedule", "chat", "research", "wiki"];

/**
 * A path of the app itself: one that starts with a single slash and has no
 * scheme, host, backslash or control character, so a button can only ever
 * go somewhere inside Keystone.
 */
export function appPath(to: unknown): string | null {
  if (typeof to !== "string" || !to.startsWith("/") || to.startsWith("//")) return null;
  if (/[\\\u0000-\u001f]/.test(to) || to.includes("://")) return null;
  return to;
}

function actionFrom(v: unknown): SuggestionAction | null {
  if (typeof v !== "object" || v === null) return null;
  const a = v as Record<string, unknown>;
  const text = (x: unknown): x is string => typeof x === "string" && x !== "";
  switch (a.type) {
    case "open": {
      const to = appPath(a.to);
      return to ? { type: "open", to } : null;
    }
    case "run_schedule":
      return text(a.schedule_id) ? { type: "run_schedule", schedule_id: a.schedule_id } : null;
    case "open_chat":
      return text(a.chat_id) ? { type: "open_chat", chat_id: a.chat_id } : null;
    case "compose":
      return text(a.text) ? { type: "compose", text: a.text } : null;
    case "research":
      return { type: "research" };
    default:
      return null;
  }
}

/**
 * The suggestions in the server's answer, in its order. One the page does
 * not understand, from a newer server, is left out, and so is anything
 * when the answer says suggestions are off.
 */
export function readSuggestions(data: unknown): Suggestion[] {
  if (typeof data !== "object" || data === null) return [];
  const reply = data as { on?: unknown; suggestions?: unknown };
  if (reply.on !== true || !Array.isArray(reply.suggestions)) return [];
  const out: Suggestion[] = [];
  for (const item of reply.suggestions) {
    if (typeof item !== "object" || item === null) continue;
    const s = item as Record<string, unknown>;
    const action = actionFrom(s.action);
    if (!action || typeof s.label !== "string" || s.label.trim() === "") continue;
    if (typeof s.kind !== "string" || !kinds.includes(s.kind) || typeof s.source !== "string" || !sources.includes(s.source)) continue;
    out.push({
      kind: s.kind as SuggestionKind,
      source: s.source as SuggestionSource,
      label: s.label,
      says: typeof s.says === "string" ? s.says : "",
      action,
    });
  }
  return out;
}

/** What the screen shows: none in an incognito new chat, which keeps nothing and so is offered nothing of the record. */
export function shownSuggestions(list: Suggestion[], incognito: boolean): Suggestion[] {
  return incognito ? [] : list;
}

/** The small icon that says where a suggestion came from, by its name in Icon.tsx. */
export function sourceIcon(source: SuggestionSource): "plug" | "scheduled" | "chats" | "search" | "memory" {
  switch (source) {
    case "connector":
      return "plug";
    case "schedule":
      return "scheduled";
    case "research":
      return "search";
    case "wiki":
      return "memory";
    default:
      return "chats";
  }
}

/** Where a press goes at once, for the actions that only open something. */
export function pathFor(action: SuggestionAction): string | null {
  if (action.type === "open") return action.to;
  if (action.type === "open_chat") return `/chats/${encodeURIComponent(action.chat_id)}`;
  return null;
}

/** Where a run that was just started is shown: its chat, or Scheduled while it has none yet. */
export function runPath(run: { chat_id?: string }): string {
  return typeof run.chat_id === "string" && run.chat_id !== "" ? `/chats/${encodeURIComponent(run.chat_id)}` : "/scheduled";
}

/** Why a run could not be started, in words for the person. code and status are the server's. */
export function runProblem(label: string, kind: string, code: string): string {
  if (kind === "signed-out") return "You are signed out. Sign in, then try again.";
  if (code === "run_open") return "It is already running. Its chat is under Scheduled.";
  if (kind === "missing") return "That scheduled task is no longer there.";
  return `“${label}” could not be started. Check that the server is running, then try again.`;
}
