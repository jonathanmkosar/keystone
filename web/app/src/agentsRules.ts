// What the Agents page lists (P8-13): the person's background tasks,
// scheduled runs and sub-agents as rows of one kind, those that wait for
// the person first, then those at work, then those that have ended.

export type AgentRow = {
  id: string;
  kind: "task" | "schedule" | "subagent";
  title: string;
  status: string;
  waiting: boolean;
  /** Where it is, or why it failed. */
  line: string;
  /** The chat it works in, which its row opens. */
  opens: string;
  /** The chat it was started from, which its stop is asked under. */
  chat: string;
  created: string;
};

type Task = { id: string; title: string; scheduled: boolean; status: string; waiting: boolean; progress?: string; error?: string; chat_id: string; work_chat_id: string; created: string };
type Sub = { id: string; title: string; status: string; waiting: boolean; progress: string; chat_id: string; work_chat_id: string; created: string };

/** A line that only says the state again is left out: the state is beside it. */
function lineOf(status: string, line: string): string {
  return line.replace(/\.$/, "").toLowerCase() === status ? "" : line;
}

const open = new Set(["queued", "starting", "running", "paused"]);

export function isOpen(r: { status: string }): boolean {
  return open.has(r.status);
}

export function rowsOf(tasks: readonly Task[], subs: readonly Sub[]): { waiting: AgentRow[]; working: AgentRow[]; ended: AgentRow[] } {
  const rows: AgentRow[] = [
    ...tasks.map((t): AgentRow => ({ id: t.id, kind: t.scheduled ? "schedule" : "task", title: t.title, status: t.status, waiting: t.waiting, line: lineOf(t.status, t.error || t.progress || ""), opens: t.work_chat_id, chat: t.chat_id, created: t.created })),
    ...subs.map((s): AgentRow => ({ id: s.id, kind: "subagent", title: s.title, status: s.status, waiting: s.waiting, line: lineOf(s.status, s.progress), opens: s.work_chat_id, chat: s.chat_id, created: s.created })),
  ].sort((a, b) => (a.created < b.created ? 1 : a.created > b.created ? -1 : 0));
  return {
    waiting: rows.filter((r) => isOpen(r) && r.waiting),
    working: rows.filter((r) => isOpen(r) && !r.waiting),
    ended: rows.filter((r) => !isOpen(r)),
  };
}

export const kindName: Record<AgentRow["kind"], string> = { task: "Background task", schedule: "Scheduled run", subagent: "Sub-agent" };

/** How soon the page reads its list again: often while something is at work. */
export function readAgainIn(anyOpen: boolean): number {
  return anyOpen ? 4000 : 30000;
}
