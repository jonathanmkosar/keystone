// Location when the agent needs it (P10-08): the pure part. The shape of the
// location_request event, when a page answers one, the approval card's three
// answers for get_location, the choice on Settings → General → Location, and
// every word they show. It imports nothing, so Node's own test runner runs it
// as it is (test/locationAsk.test.ts, decision 0501).
//
// The browser is asked from LocationRequests.ts, by askPosition in
// location.ts, only for a request this module says to answer: one that is
// pending, not yet answered by this page, not settled by a later event of
// the same id, and not long past its wait, so a stream read again from its
// first event, after a reload, never asks the browser for a request that is
// over.

/** The tool's name. */
export const locationTool = "get_location";

/** A location_request event's data: get_location asks the page for the position. It never holds one. */
export type LocationRequest = {
  id: string;
  turn_id: string;
  chat_id: string;
  call_id: string;
  /** How many decimal places the page rounds to. */
  decimals: number;
  /** How long the tool waits for the answer, in milliseconds; 0 as long as the call may run. */
  timeout_ms: number;
  status: "pending" | "answered" | "refused" | "timed_out" | "stopped";
  asked: string;
};

/** Whether a value is a location_request's data. */
export function isLocationRequest(v: unknown): v is LocationRequest {
  if (typeof v !== "object" || v === null) return false;
  const r = v as Record<string, unknown>;
  return (
    typeof r.id === "string" &&
    r.id !== "" &&
    typeof r.turn_id === "string" &&
    typeof r.chat_id === "string" &&
    typeof r.decimals === "number" &&
    typeof r.timeout_ms === "number" &&
    typeof r.status === "string"
  );
}

const listeners = new Set<(r: LocationRequest) => void>();

/** Called with each location_request event of any turn this page reads. */
export function onLocationRequest(fn: (r: LocationRequest) => void): () => void {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

/** Passes a location_request event on. It returns true, so the stream reads on. */
export function tellLocationRequest(data: string): boolean {
  try {
    const r: unknown = JSON.parse(data);
    if (isLocationRequest(r)) for (const l of listeners) l(r);
  } catch {
    // An event that does not read is passed over.
  }
  return true;
}

/**
 * How long a request may be past its wait and still be answered, for a
 * clock on the phone that runs a little behind or ahead of the server's.
 */
export const clockSlackMs = 60_000;

/** How long a page waits after a pending request before it asks the browser: a stream read again brings the request's end in the same moment. */
export const settleMs = 300;

/**
 * Whether the page should ask the browser for this request now: it is
 * pending, this page has not taken it, no event has settled it, and it is
 * not long past its wait. `seen` holds the ids this page has taken or seen
 * settled.
 */
export function shouldAnswer(r: LocationRequest, seen: ReadonlySet<string>, nowMs: number): boolean {
  if (r.status !== "pending" || seen.has(r.id)) return false;
  const asked = Date.parse(r.asked);
  if (!Number.isFinite(asked)) return true;
  const wait = r.timeout_ms > 0 ? r.timeout_ms : 24 * 3_600_000;
  return nowMs - asked <= wait + clockSlackMs;
}

/** How long the browser may take: a second less than the server waits, so a slow browser's "took too long" still reaches the tool. 0 is the browser's own wait. */
export function browserTimeoutMs(r: LocationRequest): number {
  if (r.timeout_ms <= 0) return 0;
  return Math.max(1000, r.timeout_ms - settleMs - 1000);
}

/** The body of the answer route: the rounded position, or the problem the browser gave. */
export function answerBody(r: LocationRequest, got: { ok: true; place: { latitude: number; longitude: number } } | { ok: false; problem: string }): { request: string; latitude?: number; longitude?: number; problem?: string } {
  return got.ok ? { request: r.id, latitude: got.place.latitude, longitude: got.place.longitude } : { request: r.id, problem: got.problem || "No position." };
}

/** The approval card's three answers for get_location, in the order drawn: the first is the accent button. */
export const cardAnswers = [
  { key: "account", label: "Allow for my account" },
  { key: "once", label: "Allow this time" },
  { key: "no", label: "Don't allow" },
] as const;

export type CardAnswer = (typeof cardAnswers)[number]["key"];

/** What one card answer does: the policy it stores first, if any, and the answer it gives the call. */
export function cardEffect(a: CardAnswer): { policy?: "always"; answer: "approve" | "decline" } {
  switch (a) {
    case "account":
      return { policy: "always", answer: "approve" };
    case "once":
      return { answer: "approve" };
    default:
      return { answer: "decline" };
  }
}

/** The card's words. */
export const cardWords = {
  title: "Use your location",
  summary: "An agent wants your approximate location for this chat. This page asks your browser once, and the position is rounded before it leaves your device.",
  account: "Allowed for your account. An agent reads your location when it needs it. Change it in Settings, General, Location.",
  once: "Allowed this time.",
  declined: "Not allowed. Your location was not read, and the model has been told.",
  expired: "Nobody answered in time, so your location was not read.",
  stopped: "The reply was stopped, so your location was not read.",
};

/** The three choices of Settings → General → Location, by the policy each stores. */
export const accessChoices = [
  { policy: "always", label: "Allowed", line: "An agent reads your approximate location when it needs it, without asking." },
  { policy: "ask", label: "Ask first", line: "Each time an agent wants your location, you are asked first." },
  { policy: "never", label: "Off", line: "No agent reads your location, and none is offered the tool." },
] as const;

/** The line under the Location control for a policy. */
export function accessLine(policy: string): string {
  return accessChoices.find((c) => c.policy === policy)?.line ?? accessChoices[1].line;
}

/** Whether location.composer_control is on: the composer draws its per-message control (with location.share on too). Off, or missing, it is hidden. */
export function composerControlOn(list: readonly { key: string; value: string }[]): boolean {
  return list.find((s) => s.key === "location.composer_control")?.value === "true";
}
