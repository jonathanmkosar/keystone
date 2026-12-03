// A step that failed, in plain words, and what the person can do about it
// (decision 1014, from the owner's board "Chat after a failed brief").
//
// A failed step's row says what could not be done ("Could not read your
// calendar") and, on the right, why ("Google needs a new sign-in"). Under a
// reply whose run failed there are buttons that put it right: Reconnect,
// which goes where a connector is connected again, and Run again, which
// sends the person's message once more.
//
// The server says why beside a result where the tool's own code could tell
// (the tool_result event's code and connector, a message's tool_problems).
// Nothing here reads a connector's own words for it, so nothing a server
// outside Keystone wrote back can put a button on the screen. The few
// other reasons are Keystone's own sentences, from internal/tools.
//
// Nothing here touches the page or the network, and it imports nothing, so
// Node's test runner runs it as it is (test/stepProblems.test.ts).

/** Why a tool failed, as the server says it beside the result. */
export type StepProblem = {
  /** sign_in_gone: the connector's sign-in is refused. unreachable: its server, or Google, gave no answer. */
  code: string;
  /** The connector, by the name the person knows it by: Google for Gmail and Calendar. */
  connector?: string;
};

/** The code for a connector whose sign-in no longer works, or was never made. */
export const signInGone = "sign_in_gone";

/** The code for a connector whose server, or Google, could not be reached. */
export const unreachable = "unreachable";

/** Where a connector is connected again: the same place the new chat screen's Reconnect goes. */
export const connectorsPath = "/settings/connectors";

/** A problem from the code and connector of a tool_result event, or none. */
export function readProblem(code: unknown, connector: unknown): StepProblem | undefined {
  if (typeof code !== "string" || code === "") return undefined;
  return typeof connector === "string" && connector.trim() !== "" ? { code, connector: connector.trim() } : { code };
}

/** The problem a message's tool_problems hold for one call, or none. */
export function problemOf(problems: unknown, callId: string | undefined): StepProblem | undefined {
  if (!Array.isArray(problems) || !callId) return undefined;
  for (const p of problems) {
    if (typeof p !== "object" || p === null) continue;
    const { id, code, connector } = p as Record<string, unknown>;
    if (id === callId) return readProblem(code, connector);
  }
  return undefined;
}

/**
 * What could not be done, from what the model asked for: "Read your
 * calendar" gives "Could not read your calendar". A tool's own name keeps
 * its letters: "Use notes_search" gives "Could not use notes_search".
 */
export function couldNot(asked: string): string {
  const what = asked.trim();
  if (what === "") return "Could not finish a step";
  return `Could not ${what.charAt(0).toLowerCase()}${what.slice(1)}`;
}

/**
 * The few words on the right of a step that failed: why, in plain words.
 * The server's code comes first. After it, Keystone's own sentences for a
 * tool that ran too long, broke, or could not be recorded, read from the
 * start of the result. Anything else is "failed", and the open row has the
 * tool's own words.
 */
export function failureReason(result: string | undefined, problem?: StepProblem): string {
  if (problem?.code === signInGone) return `${problem.connector || "The connector"} needs a new sign-in`;
  if (problem?.code === unreachable) return problem.connector ? `${problem.connector} could not be reached` : "The connector could not be reached";
  const text = result ?? "";
  if (/^The tool ran for longer than /.test(text)) return "took too long";
  if (/^The tool broke while it ran/.test(text)) return "broke while it ran";
  if (/^The tool ran, and its result could not be recorded/.test(text)) return "could not be recorded";
  return "failed";
}

/** What the recovery buttons read of one step. */
export type FailedStep = {
  /** The tool's result is an error. */
  failed?: boolean;
  /** The tool itself failed; false or absent for one Keystone chose not to run, or the person declined or stopped. */
  broke?: boolean;
  problem?: StepProblem;
};

/**
 * The connectors a reply's failed steps say need a new sign-in, each once,
 * in the order they failed. One with no name is "", and is offered as
 * "Reconnect it".
 */
export function reconnects(steps: readonly FailedStep[]): string[] {
  const out: string[] = [];
  for (const s of steps) {
    if (!s.failed || s.problem?.code !== signInGone) continue;
    const name = s.problem.connector ?? "";
    if (!out.includes(name)) out.push(name);
  }
  return out;
}

/** The words of a Reconnect button. */
export function reconnectLabel(connector: string): string {
  return connector === "" ? "Reconnect it" : `Reconnect ${connector}`;
}

/** What a Reconnect button says on hover. */
export function reconnectSays(connector: string): string {
  return `The sign-in for ${connector === "" ? "this connector" : connector} no longer works. Connect it again on Settings, Connectors.`;
}

/**
 * Whether a reply's run failed: a tool of it failed outright, or the turn
 * itself ended in an error. A step Keystone chose not to run, or one the
 * person declined or stopped, is not a failed run.
 */
export function runFailed(steps: readonly FailedStep[], turnError: boolean): boolean {
  return turnError || steps.some((s) => s.failed === true && s.broke === true);
}

/** The person's message a reply answered, as Run again would send it. */
export type AskedMessage = { text: string; files: number };

/**
 * The words Run again sends: the person's message just before the reply,
 * as it was written. None when there is no such message, when it is empty,
 * or when it carried files, which the words alone would leave out.
 */
export function runAgainText(asked: AskedMessage | undefined): string {
  if (!asked || asked.files > 0) return "";
  return asked.text.trim() === "" ? "" : asked.text;
}

/** What Run again says on hover. */
export const runAgainSays = "Send the same message again. The new reply comes at the end of the chat.";
