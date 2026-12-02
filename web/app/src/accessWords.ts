// Sign-in through Cloudflare Access on the screen (P2-06): how the page
// reads the Access door's answer, where it may be sent after sign-out, and
// the words of the plain page. docs/architecture/access.md has the server's
// side. No imports, so Node's own test runner runs it (`npm test`).

export type AccessPerson = { id: string; name: string };

/** What the Access door said, as the page acts on it. */
export type AccessOutcome =
  | { state: "signed-in"; person: AccessPerson } // straight into the app, no card
  | { state: "card" } // nothing was tried, or the token was refused: the sign-in card, as ever
  | { state: "no-account"; email: string; signOut: string } // the plain page, and no card
  | { state: "disabled"; said: string }; // the plain page, with the server's words

function isPerson(v: unknown): v is AccessPerson {
  if (typeof v !== "object" || v === null) return false;
  const p = v as Record<string, unknown>;
  return typeof p.id === "string" && p.id !== "" && typeof p.name === "string";
}

/**
 * A path the page may be sent to: one on this site and nothing else. A full
 * address, or one a browser would read as another site's (two slashes, a
 * backslash), is dropped, so the server's answer can never send the page away.
 */
export function sitePath(v: unknown): string {
  if (typeof v !== "string" || !v.startsWith("/")) return "";
  if (v.startsWith("//") || v.includes("\\") || /[\s\u0000-\u001f]/.test(v)) return "";
  return v;
}

/** Reads the door's 200 answer. Anything it does not know is the card. */
export function readAccessReply(data: unknown): AccessOutcome {
  if (typeof data !== "object" || data === null) return { state: "card" };
  const d = data as Record<string, unknown>;
  if (d.state === "signed_in" && isPerson(d.person)) return { state: "signed-in", person: d.person };
  if (d.state === "no_account") {
    return { state: "no-account", email: typeof d.email === "string" ? d.email : "", signOut: sitePath(d.sign_out) };
  }
  return { state: "card" };
}

/**
 * Reads the door's refusal. A disabled person gets the plain page: their
 * password would be refused too. Everything else is the card: a token that
 * did not verify, or keys that could not be fetched, leave the password a
 * whole proof by itself.
 */
export function readAccessError(code: string, said: string): AccessOutcome {
  if (code === "disabled") return { state: "disabled", said: said || accessWords.disabled };
  return { state: "card" };
}

/** Where the page goes after sign-out, from DELETE /api/v1/session's answer. */
export function leaveTo(data: unknown): string {
  if (typeof data !== "object" || data === null) return "";
  return sitePath((data as Record<string, unknown>).leave_to);
}

export const accessWords = {
  noAccountTitle: "No Keystone account",
  /** The line that names the address Cloudflare let through. */
  noAccount(email: string): string {
    return email ? `${email} has no Keystone account.` : "This email has no Keystone account.";
  },
  noAccountHelp: "You are signed in to Cloudflare Access with this email, and nobody in this Keystone has it. Ask the person who runs it to add you, or to put this email on your account.",
  another: "Use a different email",
  retry: "Try again",
  disabledTitle: "This account is disabled",
  disabled: "This account is disabled. Ask the admin to enable it.",
};
