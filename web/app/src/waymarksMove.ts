// What the Memory screen says about connecting Waymarks in one step
// (decision 1071) and about sending what Keystone's built-in memory holds
// there (decision 1072): the shapes of the two routes' answers and the
// words for a person. Pure, so it is tested as it is. The server's side is
// in docs/architecture/knowledge-waymarks.md and knowledge-crossing.md.

/** One agent the connecting made or left as it was. */
export type ConnectPart = { name: string; title: string; said: string; problem?: string };

/** POST knowledge/waymarks/connect. No token is ever in it. */
export type Connected = {
  address: string;
  roles: ConnectPart[];
  jobs: ConnectPart[];
  search?: { said: string; problem?: string };
  store: { answers: boolean; pages: number; problem?: string };
  adapter: string;
  switched: boolean;
};

export type MoveCounts = { pages: number; sources: number; sent: number; changed: number; waiting: number };

/** GET knowledge/waymarks/move. */
export type MoveState = { counts: MoveCounts; can: boolean; problem?: string; address?: string };

export type MoveItem = { kind: string; space: string; title: string; outcome: string; why: string };

/** POST knowledge/waymarks/move. */
export type MoveReport = { sent: number; sent_again: number; already: number; held: number; failed: number; left: number; items: MoveItem[]; more: boolean };

function count(n: number, one: string, many: string): string {
  return `${n} ${n === 1 ? one : many}`;
}

/** What connecting came to, in a sentence, and whether the memory is in Waymarks now. */
export function connectedWords(c: Connected): { text: string; problem: boolean } {
  if (c.store.answers && c.adapter === "waymarks") {
    return { text: `Your memory is kept in your Waymarks at ${c.address} now. Keystone can read ${count(c.store.pages, "page", "pages")} there. The token you pasted was not kept.`, problem: false };
  }
  const kept = c.adapter === "waymarks" ? "Your memory is still set to Waymarks, and cannot be read until this is put right." : "Your memory is kept where it was.";
  return { text: `Waymarks was not connected. ${c.store.problem ?? ""} ${kept}`.replace(/\s+/g, " "), problem: true };
}

/** What waits to be sent, in a sentence. Empty when nothing does. */
export function waitingWords(s: MoveState | undefined): string {
  if (!s?.can) return "";
  const { waiting, changed } = s.counts;
  const said: string[] = [];
  if (waiting > 0) said.push(`Keystone's own memory holds ${count(waiting, "page or note that is", "pages and notes that are")} not in your Waymarks.`);
  if (changed > 0) said.push(`${count(changed, "has", "have")} changed since ${changed === 1 ? "it was" : "they were"} sent.`);
  return said.join(" ");
}

/** What a send came to, one sentence for each thing that happened. */
export function sentWords(r: MoveReport): { text: string; problem: boolean } {
  const said: string[] = [];
  if (r.sent > 0) said.push(`${r.sent} went to your Waymarks.`);
  if (r.sent_again > 0) said.push(`${r.sent_again} had changed and went again.`);
  if (r.already > 0) said.push(`${r.already} ${r.already === 1 ? "was" : "were"} there already.`);
  if (r.held > 0) said.push(`${r.held} ${r.held === 1 ? "was" : "were"} held back.`);
  if (r.failed > 0) said.push(`${r.failed} failed.`);
  if (r.left > 0) said.push(`${r.left} ${r.left === 1 ? "was" : "were"} not tried.`);
  if (r.more) said.push("There is more to send: send again.");
  if (said.length === 0) said.push("There was nothing to send.");
  if (r.sent + r.sent_again > 0) said.push("They are there as sources, and can be found. Waymarks' compile job files them into pages.");
  return { text: said.join(" "), problem: r.failed + r.left > 0 };
}
