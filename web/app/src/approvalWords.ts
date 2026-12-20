// The approval card's words for an answer that covers a task (P10-30): a
// card that carries task_leave may be answered "For this task", and the
// sentence it carries says what that covers. Plain values, so the words
// are tested without a page. docs/architecture/task-leave.md has the
// server's side.

/** The tool whose approved card is a leave for a task. */
export const leaveTool = "allow_task";

type Card = { tool: string; status: string; task_leave?: string };

/** The third answer of a card that may be answered for the task, or null. */
export function taskAnswer(a: Card): { label: string; hint: string } | null {
  const hint = (a.task_leave ?? "").trim();
  if (a.status !== "pending" || hint === "") return null;
  return { label: "For this task", hint };
}

const answered: Record<string, string> = {
  approved: "Approved. It runs now.",
  declined: "Declined. It was not run, and the model has been told.",
  expired: "Nobody answered in time, so it was not run.",
  stopped: "The reply was stopped, so it was not run.",
};

/** What an answered card says became of it. */
export function answeredWords(a: Card): string {
  if (a.tool === leaveTool && a.status === "approved")
    return "Allowed. The steps it names run without asking for a while.";
  return answered[a.status] ?? a.status;
}
