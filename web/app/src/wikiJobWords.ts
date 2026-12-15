// What the wiki upkeep fold of the Scheduled screen says (P8-06, drawn to
// the owner's canvas board ScheduledStates, decision 1013): the folded
// row's counts, the sentence beside Connect Waymarks, each job's place in
// its row, and the facts behind its Details. The server says how each job
// stands (GET /api/v1/wiki-jobs, docs/architecture/wiki-jobs.md); nothing
// here touches the page or the network, so it is tested as it is.

import type { ScheduleRun } from "./api";

type Written = { what: string; id: string; detail: string };

/** One wiki job as the server says it stands. */
export type WikiJob = {
  name: string;
  title: string;
  store: string;
  secret?: string;
  principal?: string;
  grant?: string;
  on: boolean;
  problem?: string;
  when: string;
  says?: string;
  model?: string;
  budget_usd: number;
  has_token: boolean;
  schedule_id?: string;
  held: boolean;
  next?: string;
  last_run?: ScheduleRun;
  last_written?: { run_id: string; state: string; summary: string; written: Written[]; at: string };
};

/**
 * How search by meaning stands in the person's Waymarks (decision 1017):
 * whether the embedder's token is kept, and the name the vectors of the
 * person's embedding model carry. Absent for any other knowledge store.
 */
export type SearchState = { connected: boolean; model?: string };

/** Whether Connect Waymarks has search by meaning to connect: a model, and no token yet. */
export function searchWaits(s: SearchState | undefined): boolean {
  return Boolean(s && !s.connected && s.model);
}

/**
 * The line in the open fold on search by meaning. Empty for a store other
 * than Waymarks.
 */
export function searchWords(s: SearchState | undefined): string {
  if (!s) return "";
  if (s.connected) return s.model ? `Search by meaning is connected, with ${s.model}.` : "Search by meaning is connected, and you have no embedding model for it now.";
  if (s.model) return `Search by meaning is not connected yet: your pages are found by their words only. Connect Waymarks sets it up with ${s.model}.`;
  return "Search by meaning waits for an embedding model: add one in Settings, then connect Waymarks.";
}

/** Whether a Waymarks job waits only on its own token: the setup can give it one. */
export function needsSetup(j: WikiJob): boolean {
  return j.store === "waymarks" && !j.has_token && Boolean(j.secret) && Boolean(j.problem?.includes(j.secret ?? ""));
}

/** The folded row: how many jobs there are, and how they stand. */
export type Fold = {
  /** "5 jobs that keep your wiki tidy". */
  jobs: string;
  /** "4 jobs cannot run", or how many are on when all can. */
  state: string;
  /** The state is drawn in the error colour: a job cannot run. */
  bad: boolean;
};

export function foldWords(jobs: readonly WikiJob[]): Fold {
  const n = jobs.length;
  const cannot = jobs.filter((j) => Boolean(j.problem)).length;
  const on = jobs.filter((j) => j.on).length;
  let state = "All off";
  if (cannot > 0) state = `${cannot} ${cannot === 1 ? "job" : "jobs"} cannot run`;
  else if (on > 0) state = on === n ? "All on" : `${on} on`;
  return { jobs: `${n} ${n === 1 ? "job that keeps" : "jobs that keep"} your wiki tidy`, state, bad: cannot > 0 };
}

const numbers = ["No", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten", "Eleven", "Twelve"];

/**
 * The sentence beside Connect Waymarks: how many of the jobs wait on a
 * Waymarks token of their own. "Four of these jobs work on your wiki in
 * Waymarks, and Keystone is not connected to it for upkeep yet." Empty
 * when none waits. With no job waiting and search by meaning to connect,
 * it says that.
 */
export function connectWords(waiting: number, total: number, search = false): string {
  if (waiting <= 0) return search ? "Your wiki in Waymarks is found by its words only. Connecting lets Keystone find pages by what they mean." : "";
  const rest = "on your wiki in Waymarks, and Keystone is not connected to it for upkeep yet.";
  if (waiting >= total) return total === 1 ? `This job works ${rest}` : `These jobs work ${rest}`;
  return `${numbers[waiting] ?? String(waiting)} of these jobs ${waiting === 1 ? "works" : "work"} ${rest}`;
}

/** The third column of a job's row: words in the error colour, or the switch with its word. */
export type JobState = { kind: "cannot" | "switch"; says: string };

export function jobState(j: WikiJob): JobState {
  if (needsSetup(j)) return { kind: "cannot", says: "Needs a Waymarks connection" };
  if (j.problem) return { kind: "cannot", says: "Cannot run" };
  if (!j.on) return { kind: "switch", says: "Off" };
  return { kind: "switch", says: j.held ? "On, held" : "On" };
}

/**
 * The facts behind a job's Details, each a label and its value: where it
 * works and as whom, its model, its budget for each run, and for a
 * Waymarks job its grant and the secret its token is kept as.
 */
export function jobFacts(j: WikiJob): [label: string, value: string][] {
  const facts: [string, string][] = [["Store", j.store === "waymarks" ? "Waymarks" : "The built-in store"]];
  if (j.store === "waymarks" && j.principal) facts.push(["Appears in Waymarks as", j.principal]);
  facts.push(["Model", j.model || "None chosen"]);
  facts.push(["Budget", `$${j.budget_usd.toFixed(2)} a run`]);
  if (j.grant) facts.push(["Its grant", j.grant]);
  if (j.secret) facts.push([j.has_token ? "Its token is kept as" : "Its token will be kept as", j.secret]);
  return facts;
}

/** What Keystone wrote for a job's last run, in a sentence. */
export function written(j: WikiJob): string {
  const w = j.last_written;
  if (!w) return "";
  switch (w.state) {
    case "applying":
      return "Writing what its last run asked for.";
    case "applied": {
      const pages = w.written.filter((x) => x.what === "page").length;
      const issues = w.written.filter((x) => x.what === "raise" || x.what === "note" || x.what === "close").length;
      if (pages === 0 && issues === 0) return "Its last run changed nothing.";
      return `Its last run wrote ${pages} ${pages === 1 ? "page" : "pages"}${issues ? ` and ${issues} ${issues === 1 ? "issue change" : "issue changes"}` : ""}.`;
    }
    case "refused":
      return "Its last run's answer asked for more than its grant, so nothing was written.";
    case "failed":
      return "A write of its last run was refused; what came before it stays.";
    case "nothing":
      return "Its last run did not finish, so nothing was written.";
  }
  return "";
}
