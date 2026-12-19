// The approval card's words for an answer that covers a task (P10-29): a
// card for a plain click or typing on a signed-in site carries leave_site,
// and may be answered "For this task". Plain values, so the words are
// tested without a page. docs/architecture/task-leave.md has the server's
// side.

/** The tool whose approved card is a leave for a task. */
export const leaveTool = "allow_task";

type Card = { tool: string; status: string; leave_site?: string };

/** The third answer of a card that may be answered for the task, or null. */
export function taskAnswer(a: Card): { label: string; hint: string } | null {
  const site = (a.leave_site ?? "").trim();
  if (a.status !== "pending" || site === "") return null;
  return {
    label: "For this task",
    hint: `For this task: this runs, and plain steps on ${site} run without asking for a while in this chat. Paying, buying, sending, posting and deleting still ask.`,
  };
}

const answered: Record<string, string> = {
  approved: "Approved. It runs now.",
  declined: "Declined. It was not run, and the model has been told.",
  expired: "Nobody answered in time, so it was not run.",
  stopped: "The reply was stopped, so it was not run.",
};

/** What an answered card says became of it. */
export function answeredWords(a: Card): string {
  if (a.tool === leaveTool && a.status === "approved") return "Allowed. The steps it names run without asking for a while.";
  return answered[a.status] ?? a.status;
}
