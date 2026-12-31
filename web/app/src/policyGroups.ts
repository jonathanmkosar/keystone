// The Approvals screen's groups (decision 1083): Keystone's own tools
// first, then each connector's tools together, by the connector's label.
// A connector's group may be set all at once, to one policy for every tool
// it has listed. Plain values, so the grouping is tested without a page.

/** What the grouping reads of a tool. */
type Tool = { name: string; policy: string; connector?: string; no_always?: boolean; by_request?: boolean; overridden?: boolean };

/**
 * What a tool's control shows: its policy, or "request" for one the person
 * has set nothing for that runs when they ask for what it does (P23-03).
 * "request" is no policy of the server's: choosing it takes the person's own
 * policy back.
 */
export function shownPolicy(t: Tool): string {
  return t.by_request && !t.overridden ? "request" : t.policy;
}

/** The choices of a control over these tools, "request" among them when one of them can have it. */
export function choices(tools: Tool[], policies: string[]): string[] {
  if (!tools.some((t) => t.by_request)) return policies;
  return policies.flatMap((p) => (p === "always" ? [p, "request"] : [p]));
}

/** One group of the screen: a connector's tools, or Keystone's own (connector ""). */
export type PolicyGroup<T extends Tool> = { connector: string; tools: T[] };

/** Keystone's own tools first, then each connector's, by label; tools keep their order. */
export function policyGroups<T extends Tool>(tools: T[]): PolicyGroup<T>[] {
  const by = new Map<string, T[]>();
  for (const t of tools) {
    const key = t.connector ?? "";
    const list = by.get(key);
    if (list) list.push(t);
    else by.set(key, [t]);
  }
  return [...by.entries()]
    .sort(([a], [b]) => (a === "" ? -1 : b === "" ? 1 : a.localeCompare(b)))
    .map(([connector, list]) => ({ connector, tools: list }));
}

/** The value a group's own control shows: the policy every tool has, or "mixed". */
export function groupPolicy(tools: Tool[]): string {
  const first = tools[0] ? shownPolicy(tools[0]) : "";
  return tools.every((t) => shownPolicy(t) === first) ? first : "mixed";
}

/** The tools a group's control would change to the policy: those not on it already, and for always none that may not be. */
export function toChange<T extends Tool & { no_always?: boolean }>(tools: T[], policy: string): T[] {
  return tools.filter((t) => shownPolicy(t) !== policy && !(policy === "always" && t.no_always) && !(policy === "request" && !t.by_request));
}

/** The line under a connector's control. */
export function groupNote(connector: string, count: number, policy: string): string {
  const tools = count === 1 ? "its one tool" : `all ${count} of its tools`;
  const now =
    policy === "always"
      ? `${connector} runs without asking, in every chat, task and scheduled run.`
      : policy === "never"
        ? `${connector}'s tools are kept from the model.`
        : policy === "request"
          ? `${connector} runs what you ask for, and shows you a card for anything else.`
          : policy === "ask"
          ? `Each step of ${connector} shows you a card first.`
          : `Its tools are set differently; open the list to see each one.`;
  return `Sets ${tools} at once. ${now}`;
}

/** What the search reads of a tool. */
type Findable = Tool & { description?: string; label?: string };

/**
 * Whether a tool answers the screen's search: every word of the query is
 * in its name, its words on the screen, its description or its connector's
 * label, case and the name's underscores aside.
 */
export function matches(t: Findable, query: string): boolean {
  const words = query.toLowerCase().split(/\s+/).filter((w) => w !== "");
  if (words.length === 0) return true;
  const hay = [t.name, t.name.replace(/_/g, " "), t.label ?? "", t.description ?? "", t.connector ?? ""].join(" ").toLowerCase();
  return words.every((w) => hay.includes(w));
}

/** The tools Allow all would change: those not on always yet that may be set to it. */
export function allowAllTargets<T extends Tool & { no_always?: boolean }>(tools: T[]): T[] {
  return tools.filter((t) => t.policy !== "always" && !t.no_always);
}

/** A group's count line: how many of its tools are on each policy. */
export function groupCounts(tools: Tool[]): string {
  const n = (p: string) => tools.filter((t) => shownPolicy(t) === p).length;
  const parts = [`${n("always")} always`];
  if (n("request") > 0) parts.push(`${n("request")} on request`);
  if (n("ask") > 0 || n("request") === 0) parts.push(`${n("ask")} ask`);
  if (n("never") > 0) parts.push(`${n("never")} never`);
  return parts.join(" · ");
}
