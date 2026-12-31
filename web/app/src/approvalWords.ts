// The approval card's words for an answer that covers a task (P10-30): a
// card that carries task_leave may be answered "Skip the review" (called
// "For this task" until decision 1083), and the
// sentence it carries says what that covers. Plain values, so the words
// are tested without a page. docs/architecture/task-leave.md has the
// server's side.
//
// P10-31: a card that carries always may be answered "Always" instead: the
// tools its sentence names run without asking from then on, in every chat,
// and after outside content Keystone's own review of each step is the net.
// A card that carries both is drawn with Always, and one remembered answer
// is enough. docs/architecture/step-review.md has the server's side.

/** The tool whose approved card is a leave for a task. */
export const leaveTool = "allow_task";

type Card = { tool: string; status: string; task_leave?: string; always?: string };

/** The third answer of a card that may be answered for the task, or null. */
export function taskAnswer(a: Card): { label: string; hint: string } | null {
  const hint = (a.task_leave ?? "").trim();
  if (a.status !== "pending" || hint === "") return null;
  return { label: "Skip the review", hint };
}

/** The answer that is remembered for good, of a card that carries it, or null (P10-31). */
export function alwaysAnswer(a: Card): { label: string; hint: string } | null {
  const hint = (a.always ?? "").trim();
  if (a.status !== "pending" || hint === "") return null;
  return { label: "Always", hint };
}

/** The route a card's third answer is sent to. */
export type ThirdRoute = "approve-always" | "approve-task";

/**
 * The one answer a card shows between Approve and Not now: Always when the
 * card carries it, "Skip the review" when it carries only that, or null.
 */
export function thirdAnswer(a: Card): { how: ThirdRoute; label: string; hint: string } | null {
  const always = alwaysAnswer(a);
  if (always) return { how: "approve-always", ...always };
  const task = taskAnswer(a);
  return task ? { how: "approve-task", ...task } : null;
}

/** What a card says once it was answered Always. */
export const alwaysAnswered = "Approved. It runs now, and from now on it runs without asking.";

/**
 * What runs and what asks whatever a tool's policy says, behind the i on the
 * Approvals screen. A request is its own approval since P23-03.
 */
export const stillAsks = [
  "On request: what you asked for runs, and anything else shows you a card. A tool you have set nothing for is on it, unless you switched that off below.",
  "Keystone checks the step against what you asked, in your own words. It shows you a card when it cannot tie the two, or when you switched that check off.",
  "Anything that reaches somebody you did not name asks.",
  "Anything that moves money asks every time, also when you asked for it.",
  "After a chat reads outside content, such as a web page or an email, a step that changes something does not run on Always alone.",
  "Opening a web address the agent wrote itself asks too.",
];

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

/**
 * The cards a chat draws: only the calls that still wait for an answer
 * (interface 036). An answered card leaves the stack at once, and the
 * call's own step, in the reply's work box, says what became of it.
 */
export function waitingCards<T extends { status: string }>(list: T[]): T[] {
  return list.filter((a) => a.status === "pending");
}

/**
 * The tag the step of a call wears once the person approved its card, by
 * the answer they gave: how is the route a third answer was sent to, when
 * that was the answer. A call that was not approved has none: its step
 * says in its own words that it was declined, stopped or never answered.
 */
export function answeredTag(a: Card, how?: ThirdRoute): string {
  if (a.status !== "approved") return "";
  if (a.tool === leaveTool) return "allowed";
  if (how === "approve-always") return "always approved";
  if (how === "approve-task") return "approved, review skipped";
  return "approved";
}
