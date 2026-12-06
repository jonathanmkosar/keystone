// What a tool step says on the screen: one readable line from the tool's
// name and what it was sent, in the present while it runs and in the past
// once it has answered, and a few words on the right about what came back.
// The server sends only the name, the input and the result (decision 0204).
//
// A tool this file does not know is still shown: "Used <name>", with the
// first few values it was sent.

import type { IconName } from "./Icon";
import { sourcesOfText } from "./citations";
import { proposalLabel } from "./proposedWords";
import { answeredWords } from "./searchWords";
import { failureReason, type StepProblem } from "./stepProblems";

export type ToolLine = {
  icon: IconName;
  /** What it is doing, while it runs. */
  running: string;
  /** What the model asked for, for a step that was not run or gave no result. */
  asked: string;
  /** What it did, once it has answered. */
  done: string;
  /** A few words on what came back, shown on the right. Empty for none. */
  meta: string;
};

type Args = Record<string, unknown>;

function parse(input: string): Args {
  try {
    const v: unknown = JSON.parse(input || "{}");
    return v && typeof v === "object" && !Array.isArray(v) ? (v as Args) : {};
  } catch {
    return {};
  }
}

function cut(text: string, most: number): string {
  const one = text.replace(/\s+/g, " ").trim();
  return one.length > most ? one.slice(0, most - 1).trimEnd() + "…" : one;
}

function quoted(v: unknown, most = 48): string {
  return typeof v === "string" && v.trim() !== "" ? `“${cut(v, most)}”` : "";
}

/** The input as a short line: its plain values, in order, cut short. */
export function inputSummary(input: string, most = 64): string {
  const parts: string[] = [];
  for (const [key, v] of Object.entries(parse(input))) {
    if (typeof v === "string" && v.trim() !== "") parts.push(`${key.replace(/_/g, " ")} ${quoted(v, 32)}`);
    else if (typeof v === "number" || typeof v === "boolean") parts.push(`${key.replace(/_/g, " ")} ${String(v)}`);
  }
  return cut(parts.join(", "), most);
}

// The words a result opens with, for the tools that come with Keystone. They
// are the server's, in internal/tools/builtin.
function matches(result: string | undefined): string {
  if (result === undefined) return "";
  const found = /^(\d+) match(es)? for /.exec(result);
  if (found) return found[1] === "1" ? "1 match" : `${found[1]} matches`;
  return /^No other chat matches/.test(result) ? "none found" : "";
}

function chatTitle(result: string | undefined): string {
  const m = result === undefined ? null : /^Chat \S+: "((?:[^"\\]|\\.)*)"/.exec(result);
  if (!m) return "";
  try {
    return JSON.parse(`"${m[1]}"`) as string;
  } catch {
    return m[1];
  }
}

const known: Record<string, (args: Args, result: string | undefined) => ToolLine> = {
  current_time: () => ({ icon: "scheduled", running: "Checking the date and time", asked: "Check the date and time", done: "Checked the date and time", meta: "" }),
  search_chats: (args, result) => {
    const q = quoted(args.query);
    return {
      icon: "search",
      running: q ? `Searching your chats for ${q}` : "Searching your chats",
      asked: q ? `Search your chats for ${q}` : "Search your chats",
      done: q ? `Searched your chats for ${q}` : "Searched your chats",
      meta: matches(result),
    };
  },
  read_chat: (_args, result) => {
    const title = chatTitle(result);
    return { icon: "chats", running: "Reading one of your chats", asked: "Read one of your chats", done: title ? `Read ${quoted(title, 56)}` : "Read one of your chats", meta: "" };
  },
  // Background tasks (P8-01): the task's title, or the first words of its task.
  start_background_task: (args) => {
    const t = quoted(args.title) || quoted(args.task);
    return {
      icon: "agents",
      running: t ? `Starting a background task, ${t}` : "Starting a background task",
      asked: t ? `Start a background task, ${t}` : "Start a background task",
      done: t ? `Started a background task, ${t}` : "Started a background task",
      meta: "",
    };
  },
  // Research proposed in the middle of a reply (P8-08): the card after the
  // step asks; the step is never an approval card.
  propose_research: (args) => {
    const q = quoted(args.question);
    return { icon: "search", running: "Proposing research", asked: q ? `Propose research on ${q}` : "Propose research", done: q ? `Proposed research on ${q}` : "Proposed research", meta: "" };
  },
  // Sub-agents (P8-02). A call is drawn as its row and lanes (Subagents.tsx);
  // these words are for an approval card of a person who set it to ask.
  run_subagents: (args) => {
    const n = Array.isArray(args.agents) ? args.agents.length : 0;
    const many = n === 1 ? "a sub-agent" : n > 1 ? `${n} sub-agents in parallel` : "sub-agents";
    return { icon: "agents", running: `Running ${many}`, asked: `Run ${many}`, done: `Ran ${many}`, meta: "" };
  },
  // Artifacts (P9-03). A call that made or changed one is drawn as its card
  // (ArtifactCard.tsx); these words are for a call that failed, the
  // approval card of a person who set one to ask, and reading one.
  create_artifact: (args) => {
    const t = quoted(args.title);
    return { icon: "artifacts", running: t ? `Making the artifact ${t}` : "Making an artifact", asked: t ? `Make the artifact ${t}` : "Make an artifact", done: t ? `Made the artifact ${t}` : "Made an artifact", meta: "" };
  },
  update_artifact: () => ({ icon: "artifacts", running: "Changing an artifact", asked: "Change an artifact", done: "Changed an artifact", meta: "" }),
  read_artifact: (args) => ({
    icon: "artifacts",
    running: args.artifact_id ? "Reading an artifact" : "Listing this chat's artifacts",
    asked: args.artifact_id ? "Read an artifact" : "List this chat's artifacts",
    done: args.artifact_id ? "Read an artifact" : "Listed this chat's artifacts",
    meta: "",
  }),
  // The connectors' (P7-04): a connector's own tools read as "Used notes_search: …".
  load_tools: (args) => {
    const names = Array.isArray(args.names) ? args.names.filter((n): n is string => typeof n === "string") : [];
    const which = names.length === 0 ? "connector tools" : cut(names.join(", "), 64);
    return { icon: "plug", running: `Loading ${which}`, asked: `Load ${which}`, done: `Loaded ${which}`, meta: names.length > 1 ? `${names.length} tools` : "" };
  },
  // Gmail and Calendar (P12-02): their tools, read as what they do to the person's mail and calendar.
  gmail_search: (args) => {
    const q = quoted(args.query);
    return { icon: "mail", running: q ? `Searching your mail for ${q}` : "Reading your newest mail", asked: q ? `Search your mail for ${q}` : "Read your newest mail", done: q ? `Searched your mail for ${q}` : "Read your newest mail", meta: "" };
  },
  gmail_read: () => ({ icon: "mail", running: "Reading an email", asked: "Read an email", done: "Read an email", meta: "" }),
  gmail_draft: (args) => {
    const to = recipients(args.to);
    return { icon: "mail", running: `Drafting an email${to}`, asked: `Draft an email${to}`, done: `Drafted an email${to}`, meta: "not sent" };
  },
  gmail_send: (args) => {
    const to = recipients(args.to);
    return { icon: "mail", running: `Sending an email${to}`, asked: `Send an email${to}`, done: `Sent an email${to}`, meta: "" };
  },
  calendar_list_events: () => ({ icon: "calendar", running: "Reading your calendar", asked: "Read your calendar", done: "Read your calendar", meta: "" }),
  calendar_get_event: () => ({ icon: "calendar", running: "Reading an event", asked: "Read an event", done: "Read an event", meta: "" }),
  calendar_create_event: (args) => {
    const t = quoted(args.title);
    return { icon: "calendar", running: `Adding ${t || "an event"} to your calendar`, asked: `Add ${t || "an event"} to your calendar`, done: `Added ${t || "an event"} to your calendar`, meta: guestCount(args.guests) };
  },
  calendar_update_event: (args) => {
    const t = quoted(args.title) || "an event";
    return { icon: "calendar", running: `Changing ${t}`, asked: `Change ${t}`, done: `Changed ${t}`, meta: guestCount(args.guests) };
  },
  calendar_delete_event: (args) => {
    const t = quoted(args.title) || "an event";
    return { icon: "calendar", running: `Deleting ${t}`, asked: `Delete ${t}`, done: `Deleted ${t}`, meta: guestCount(args.guests) };
  },
  // The web tools (P7-03). Their results are numbered sources: citations.tsx.
  web_search: (args, result) => {
    const q = quoted(args.query);
    const found = result === undefined ? -1 : sourcesOfText(result).length;
    // Who answered, when it was not the first provider tried (P7-08).
    const from = answeredWords(result);
    const count = found < 0 ? "" : found === 0 ? "nothing found" : found === 1 ? "1 result" : `${found} results`;
    return {
      icon: "web",
      running: q ? `Searching the web for ${q}` : "Searching the web",
      asked: q ? `Search the web for ${q}` : "Search the web",
      done: q ? `Searched the web for ${q}` : "Searched the web",
      meta: [count, from].filter(Boolean).join(" · "),
    };
  },
  web_fetch: (args, result) => {
    const site = siteOf(args.url);
    const title = result === undefined ? "" : (sourcesOfText(result)[0]?.title ?? "");
    const named = title !== "" && !/^https?:\/\//.test(title);
    return {
      icon: "web",
      running: site ? `Reading ${site}` : "Reading a web page",
      asked: site ? `Read ${site}` : "Read a web page",
      done: named ? `Read ${quoted(title, 56)}` : site ? `Read ${site}` : "Read a web page",
      meta: named ? site : "",
    };
  },
  // Browser use (P10-03): the agent's own browser. A step that took a
  // screenshot shows it under the row (BrowserShot.tsx).
  browser_open: (args, result) => {
    const site = siteOf(args.url);
    const title = browserTitle(result);
    return {
      icon: "web",
      running: site ? `Opening ${site} in the agent's browser` : "Opening a page in the agent's browser",
      asked: site ? `Open ${site} in the agent's browser` : "Open a page in the agent's browser",
      done: title ? `Opened ${quoted(title, 56)}` : site ? `Opened ${site}` : "Opened a page",
      meta: title ? site : "",
    };
  },
  browser_read: (_args, result) => {
    const title = browserTitle(result);
    const n = result === undefined ? 0 : (result.match(/^\[\d+\] /gm) ?? []).length;
    return {
      icon: "web",
      running: "Reading the page in the agent's browser",
      asked: "Read the page in the agent's browser",
      done: title ? `Read ${quoted(title, 56)}` : "Read the page",
      meta: n === 1 ? "1 element" : n > 1 ? `${n} elements` : "",
    };
  },
  browser_click: (args) => {
    const what = quoted(args.label, 40) || (typeof args.element === "number" ? `element ${args.element}` : "an element");
    return { icon: "web", running: `Clicking ${what}`, asked: `Click ${what} in the agent's browser`, done: `Clicked ${what}`, meta: "" };
  },
  browser_type: (args) => {
    const what = quoted(args.label, 32) || (typeof args.element === "number" ? `element ${args.element}` : "a field");
    const text = quoted(args.text, 32);
    return {
      icon: "web",
      running: text ? `Typing ${text} into ${what}` : `Typing into ${what}`,
      asked: text ? `Type ${text} into ${what} in the agent's browser` : `Type into ${what} in the agent's browser`,
      done: text ? `Typed ${text} into ${what}` : `Typed into ${what}`,
      meta: "",
    };
  },
  browser_screenshot: () => ({ icon: "web", running: "Taking a screenshot of the agent's browser", asked: "Take a screenshot of the agent's browser", done: "Took a screenshot", meta: "" }),
  browser_back: () => ({ icon: "web", running: "Going back a page", asked: "Go back a page in the agent's browser", done: "Went back a page", meta: "" }),
  // P10-10: Keystone signs in; the step never shows a user name or a password.
  browser_sign_in: (args) => {
    const site = typeof args.site === "string" ? args.site.slice(0, 80) : "a site";
    return { icon: "web", running: `Signing in to ${site}`, asked: `Sign in to ${site} in the agent's browser`, done: `Signed in to ${site}`, meta: "" };
  },
  // Decision 1022: a payment with a saved card; the step names the total and the site, never the card's number.
  browser_pay: (args) => {
    const site = typeof args.site === "string" ? args.site.slice(0, 80) : "a site";
    const total = typeof args.total === "string" ? args.total.slice(0, 30) : "";
    const what = total ? `${total} on ${site}` : `on ${site}`;
    return { icon: "web", running: `Paying ${what}`, asked: `Pay ${what} with your saved card`, done: `Paid ${what}`, meta: "" };
  },
};

/** The title of the page a browser step's result names, from the server's own first line, or "". */
function browserTitle(result: string | undefined): string {
  if (result === undefined) return "";
  const m = /The browser shows the page “([^”]*)” at /.exec(result.split("\n", 1)[0]);
  return m ? m[1] : "";
}

/** " to a, b" for an email's recipients (P12-02), cut short; empty for none. */
function recipients(v: unknown): string {
  const list = Array.isArray(v) ? v.filter((x): x is string => typeof x === "string" && x.trim() !== "") : [];
  return list.length === 0 ? "" : ` to ${cut(list.join(", "), 56)}`;
}

/** How many guests an event's call names (P12-02), for the right of its row. */
function guestCount(v: unknown): string {
  const n = Array.isArray(v) ? v.filter((x) => typeof x === "string" && x.trim() !== "").length : 0;
  return n === 0 ? "" : n === 1 ? "1 guest" : `${n} guests`;
}

/** The site of an address, for a row: its host without "www.". */
function siteOf(v: unknown): string {
  if (typeof v !== "string" || v.trim() === "") return "";
  try {
    return new URL(v.includes("://") ? v : "https://" + v).host.replace(/^www\./, "");
  } catch {
    return cut(v, 40);
  }
}

/** The line for one tool step. `result` is undefined until the tool has answered. */
export function toolLine(name: string, input: string, result: string | undefined): ToolLine {
  const describe = known[name];
  if (describe) return describe(parse(input), result);
  const what = inputSummary(input);
  const tail = what ? `: ${what}` : "";
  return { icon: "tool", running: `Using ${name}${tail}`, asked: `Use ${name}${tail}`, done: `Used ${name}${tail}`, meta: "" };
}

/** The title of an approval card (P7-02): what the model asks to do, for a tool this file knows, or "Run <name>". */
export function toolTitle(name: string, input: string): string {
  const describe = known[name];
  return describe ? describe(parse(input), undefined).asked : `Run ${name}`;
}

// Where a tool's words with nothing sent would mislead on a settings row.
const labels: Record<string, string> = {
  gmail_search: "Search your mail",
  read_artifact: "Read this chat's artifacts",
  load_tools: "Load a connector's tools",
  browser_pay: "Pay with a saved card",
};

/**
 * A tool's plain name for a settings row (Settings, Approvals): the words
 * the chat's work box uses for it, with nothing sent. Empty for a tool this
 * file does not know, such as a connector's own, which keeps its name.
 */
export function toolLabel(name: string): string {
  const describe = known[name];
  return labels[name] ?? (describe ? describe({}, undefined).asked : "");
}

/** The first sentence of a tool's description, which is written for the model and runs long. */
export function firstSentence(text: string): string {
  const one = text.trim();
  const m = /^[\s\S]*?[.!?](?=\s|$)/.exec(one);
  return m ? m[0] : one;
}

/**
 * How a step that came back as an error is labelled. The record keeps only
 * the result's words, so the server's own sentences are read: a tool that
 * was not run (it needs an approval, the turn was at its step limit, or
 * tools are off) and a tool that was stopped are told from one that failed.
 * The words are in internal/tools and internal/turn/tools.go. `broke` is
 * true for a tool that failed, which is drawn in the error colour; a tool
 * Keystone chose not to run is not an error of the tool's.
 *
 * For a tool that failed the words say why (decision 1014): the server's
 * own code where the tool could tell, such as "Google needs a new
 * sign-in", then Keystone's own sentences, then "failed"
 * (stepProblems.ts). The row then reads "Could not …" (couldNot).
 */
export function errorLabel(result: string | undefined, problem?: StepProblem): { text: string; broke: boolean } {
  const text = result ?? "";
  if (problem) return { text: failureReason(text, problem), broke: true }; // the tool's own code said why
  const proposal = proposalLabel(text); // propose_research's own words (P8-08, proposedWords.ts)
  if (proposal !== "") return { text: proposal, broke: false };
  if (/turn was stopped/i.test(text)) return { text: "stopped", broke: false };
  if (/\bdeclined\b/i.test(text)) return { text: "declined", broke: false }; // the person said no (P7-02)
  if (/\bwas not run\b|\bno tool was run\b/i.test(text)) return { text: "not run", broke: false };
  if (/^There is no tool named/.test(text)) return { text: "no such tool", broke: true };
  // The web tools' own words, in internal/tools/web: no key yet, or a chat held for sensitive content.
  if (/^Web search is not set up/.test(text)) return { text: "not set up", broke: false };
  if (/is off in this chat/.test(text)) return { text: "off in this chat", broke: false };
  // Browser use's own words, in internal/tools/browser and its guard (P10-03).
  if (/^Browser use is off/.test(text)) return { text: "browser use off", broke: false };
  if (/never (signs in|pays|types into|downloads|sends a file)|on the list of sites the browser does not open/.test(text)) return { text: "refused", broke: false };
  return { text: failureReason(text), broke: true };
}
