// Signing in from the chat (P10-10): the pure part of the cards. The shape
// of a signin_request event, how the page passes events on, which answer a
// card sends, and every word the cards show. It imports nothing, so Node's
// own test runner runs it as it is (test/signInCardWords.test.ts, decision
// 0501).
//
// A user name, a password or a code the person types in a card is held by
// the card's own inputs until Sign in sends it to Keystone's route, and is
// then forgotten: it is never put in an event, in storage, in the console or
// in the chat.

/** A signin_request event's data: a card browser_sign_in shows. It never holds a user name, a password or a code. */
export type SignInRequest = {
  id: string;
  turn_id: string;
  chat_id: string;
  call_id: string;
  /** sign_in (the user name and the password), code (a one-time code) or check (the sign-in view). */
  card: "sign_in" | "code" | "check";
  site: string;
  site_id?: string;
  /** The site refused what the card gave before. */
  refused?: boolean;
  timeout_ms: number;
  status: "pending" | "answered" | "not_now" | "timed_out" | "stopped";
  asked: string;
};

const cardKinds = new Set(["sign_in", "code", "check"]);
const statuses = new Set(["pending", "answered", "not_now", "timed_out", "stopped"]);

/** Whether a value is a signin_request's data. */
export function isSignInRequest(v: unknown): v is SignInRequest {
  if (typeof v !== "object" || v === null) return false;
  const r = v as Record<string, unknown>;
  return (
    typeof r.id === "string" &&
    r.id !== "" &&
    typeof r.turn_id === "string" &&
    typeof r.chat_id === "string" &&
    typeof r.site === "string" &&
    typeof r.card === "string" &&
    cardKinds.has(r.card) &&
    typeof r.status === "string" &&
    statuses.has(r.status)
  );
}

const listeners = new Set<(r: SignInRequest) => void>();

/** Called with each signin_request event of any turn this page reads. */
export function onSignInRequest(fn: (r: SignInRequest) => void): () => void {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

/** Passes a signin_request event on. It returns true, so the stream reads on. */
export function tellSignInRequest(data: string): boolean {
  try {
    const r: unknown = JSON.parse(data);
    if (isSignInRequest(r)) for (const l of listeners) l(r);
  } catch {
    // An event that does not read is passed over.
  }
  return true;
}

/** The body a card's answer sends to POST .../signin. */
export type SignInAnswer = {
  request: string;
  username?: string;
  password?: string;
  remember?: boolean;
  code?: string;
  done?: boolean;
  not_now?: boolean;
};

/** The sign-in card's answer, or a reason it cannot be sent yet. The user name is trimmed; the password is sent as typed. */
export function signInAnswer(request: string, username: string, password: string, remember: boolean): SignInAnswer | string {
  const user = username.trim();
  if (user === "") return "Type the user name or email you sign in to the site with.";
  if (password === "") return "Type the site's password.";
  return { request, username: user, password, remember };
}

/** The code card's answer, or a reason it cannot be sent yet: spaces and dashes are kept, as the server takes them. */
export function codeAnswer(request: string, code: string): SignInAnswer | string {
  const c = code.trim();
  if (c === "") return "Type the code the site sent you.";
  if (c.length > 32 || !/^[\p{L}\p{N} -]+$/u.test(c)) return "A code is the letters and digits the site sent, at most 32.";
  return { request, code: c };
}

/** Whether a card still waits for the person, by its status and how long it may wait. */
export function stillWaiting(r: SignInRequest, now: number): boolean {
  if (r.status !== "pending") return false;
  const asked = Date.parse(r.asked);
  return Number.isNaN(asked) || r.timeout_ms <= 0 || now < asked + r.timeout_ms;
}

/** Words of the cards. */
export const cardWords = {
  signInTitle: (site: string) => `Sign in to ${site}`,
  signInWhy: (site: string) => `The agent needs your ${site} sign-in. Keystone types it into ${site} itself; the agent never sees it.`,
  refused: (site: string) => `${site} did not take that password. Check it and try again.`,
  username: "User name or email",
  password: "Password",
  show: "Show",
  hide: "Hide",
  remember: "Remember for the agent",
  rememberHint: "Saved in your vault, sealed, and typed only on this site. Change or remove it in Settings, General, Browser use.",
  signIn: "Sign in",
  notNow: "Not now",
  codeTitle: (site: string) => `${site} sent you a code`,
  codeWhy: "Type the code from your phone or email. Keystone types it into the site and keeps it nowhere.",
  codeAgain: "The site did not take that code. Type the newest one.",
  code: "Code",
  sendCode: "Send code",
  checkTitle: (site: string) => `${site} wants to check it's you`,
  checkWhy: "Keystone does not do this part. Open the sign-in view and finish it yourself, or do what the site asks on your phone, then tap Done.",
  openView: "Open the sign-in view",
  done: "Done",
  sending: "Sending to Keystone…",
  answered: (r: SignInRequest) => (r.card === "check" ? `Thanks. Keystone goes on signing in to ${r.site}.` : r.card === "code" ? "Code sent. Keystone goes on signing in." : `Keystone is signing in to ${r.site}.`),
  notNowDone: "Not now. The agent was told.",
  timedOut: "Nobody answered in time, so the agent was told.",
  stopped: "The reply was stopped.",
  failed: "That did not reach Keystone. Check that the server is running, then try again.",
  gone: "This card was already answered, or its wait ended.",
  signedOut: "You are signed out. Sign in, then answer again.",
};

/** What a card says once it no longer waits. */
export function settledWords(r: SignInRequest): string {
  switch (r.status) {
    case "answered":
      return cardWords.answered(r);
    case "not_now":
      return cardWords.notNowDone;
    case "timed_out":
      return cardWords.timedOut;
    case "stopped":
      return cardWords.stopped;
  }
  return "";
}

/** The site's line in Signed-in sites about its saved password (P10-10). */
export function passwordLine(site: { password?: boolean; signin?: string }): string {
  if (!site.password) return "No password saved.";
  return site.signin === "ask" ? "Password saved. Asks you first each time." : "Password saved. Signs in by itself.";
}
