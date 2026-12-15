// The words of the research card (P8-07): what it says while the plan is
// made, about how long the research will take, the budget, where an
// answered card stands, and why an answer was refused. Kept apart from the
// screens and with no imports, so Node's own test runner runs it as it is
// (test/researchOfferWords.test.ts, decision 0501).
//
// Provisional on the agent mockups (P1-05): there is no mockup of the card.

/** A task made for the card, as the server sends its card (researchCalls.ts). */
export type CardWords = {
  state: "waiting" | "started" | "edited" | "answered";
  offer: "card" | "action";
  ready: boolean;
  minutes: number;
  /** The report a follow-up's card extends (P8-09). */
  extends?: { title: string; parts: number };
};

/** The task's own facts the card's words need. */
export type TaskWords = {
  status: string;
  stage?: string;
  plan: { title: string; task: string }[];
  error?: { code: string; message: string };
};

/** About how long, in words: "About 6 minutes". */
export function minutesWords(minutes: number): string {
  if (!Number.isFinite(minutes) || minutes < 1) return "";
  if (minutes < 60) return minutes === 1 ? "About a minute" : `About ${minutes} minutes`;
  const hours = Math.round(minutes / 6) / 10;
  return hours === 1 ? "About an hour" : `About ${hours} hours`;
}

/** The budget, in words, from millionths of a US dollar: "Up to $3.00". */
export function budgetWords(micros: number): string {
  if (!Number.isFinite(micros) || micros <= 0) return "No budget for paid models: only local ones";
  return `Up to $${(micros / 1_000_000).toFixed(2)}`;
}

/** The card's head: what it asks, or where it stands once answered. */
export function cardHead(card: CardWords, task: TaskWords): string {
  if (card.extends) return extendHead(card, task); // P8-09
  switch (card.state) {
    case "started":
      return "Research started";
    case "edited":
      return "Research started with your parts";
    case "answered":
      return "Answered instead";
  }
  if (task.status === "failed") return "Research could not plan";
  return card.ready ? "Research this?" : "Making a plan first";
}

/** The head of a card that extends a report (P8-09). */
export function extendHead(card: CardWords, task: TaskWords): string {
  switch (card.state) {
    case "started":
      return "Extending the report";
    case "edited":
      return "Extending the report with your parts";
    case "answered":
      return "Answered instead";
  }
  if (task.status === "failed") return "Research could not plan";
  return card.ready ? "Extend the report?" : "Making a plan first";
}

/** What a card that extends a report adds: the report, and that its findings are a new version of it. */
export function extendsWords(card: CardWords): string {
  if (!card.extends) return "";
  return `What it finds goes into the report “${card.extends.title}”, as a new version. The report's sources keep their numbers.`;
}

/** The action below a reply research was offered on: to research it, or to extend the chat's report (P8-09). */
export function insteadWords(kind: string | undefined): { label: string; title: string } {
  if (kind === "extend") {
    return { label: "Extend the report instead", title: "Make a plan for a small research pass whose findings go into this chat's report, and see it before anything starts" };
  }
  return { label: "Research this instead", title: "Make a plan for research on this question, and see it before anything starts" };
}

/** The line under an answered or failed card, or nothing while it asks. */
export function cardAfter(card: CardWords, task: TaskWords): string {
  if (card.state === "answered") {
    return card.offer === "card" ? "You chose an ordinary reply. It is the other branch of this message." : "You kept the reply above.";
  }
  if (card.state === "waiting" && task.status === "failed") {
    return `${task.error?.message ?? "The plan failed."} You can still have an ordinary reply.`;
  }
  return "";
}

/** The parts the person wrote, tidied as the server tidies them: a part with neither words dropped, a missing title or task filled from the other. */
export function tidyPlan(plan: { title: string; task: string }[]): { title: string; task: string }[] {
  const line = (s: string) => s.split(/\s+/).filter(Boolean).join(" ");
  const out: { title: string; task: string }[] = [];
  for (const p of plan) {
    let title = line(p.title);
    let task = line(p.task);
    if (title === "" && task === "") continue;
    if (task === "") task = title;
    if (title === "") title = task.split(" ").slice(0, 6).join(" ").replace(/[.,;:]+$/, "");
    out.push({ title, task });
  }
  return out;
}

/** Whether an edited plan can be sent: one part at least, and no more than most. */
export function planProblem(plan: { title: string; task: string }[], most: number): string {
  const n = tidyPlan(plan).length;
  if (n === 0) return "Give the plan at least one part.";
  if (most > 0 && n > most) return `A research task takes at most ${most} parts. Remove ${n - most}.`;
  return "";
}

/** Why an answer on the card was refused, in words for the person. */
export function cardProblem(code: string | undefined, said: string | undefined, signedOut: boolean): string {
  if (signedOut) return "You are signed out. Sign in, then answer again.";
  switch (code) {
    case "too_many_research":
      return "As many research tasks as you may have at once are under way. Wait for one to end, or stop one, then start this.";
    case "plan_not_ready":
      return "The plan is still being made. Start it once it shows.";
    case "answered":
      return "This card has its answer already.";
  }
  if (said) return `It was refused: ${said}.`;
  return "Your answer did not reach Keystone. Check that the server is running, then try again.";
}
