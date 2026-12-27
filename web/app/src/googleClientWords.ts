// The Google client's rules on the screen (decision 1106): what is read out
// of the file Google gives with a new client, whether a return address is
// one Google takes, and what of a sign-in the phone app started goes back
// to the app. Plain functions, tested by test/googleClientWords.test.ts.

/** The page Google sends a browser back to. */
export const returnPath = "/settings/connectors/google";

export type GoogleFile = { id: string; secret: string; returns: string[] };

/**
 * Reads the JSON file Google gives with a client: {"web": {"client_id", "client_secret", "redirect_uris"}}.
 * A string back is why it cannot be used. It never repeats what was pasted.
 */
export function readGoogleFile(text: string): GoogleFile | string {
  let data: unknown;
  try {
    data = JSON.parse(text);
  } catch {
    return "That is not the JSON file Google gave you.";
  }
  const top = (data ?? {}) as { web?: unknown; installed?: unknown };
  if (top.installed && !top.web) return "That client is for a desktop app. Make one of the type Web application.";
  const web = (top.web ?? {}) as { client_id?: unknown; client_secret?: unknown; redirect_uris?: unknown };
  if (typeof web.client_id !== "string" || !web.client_id || typeof web.client_secret !== "string" || !web.client_secret)
    return "That file has no client ID and secret in it.";
  return { id: web.client_id, secret: web.client_secret, returns: Array.isArray(web.redirect_uris) ? web.redirect_uris.filter((r): r is string => typeof r === "string") : [] };
}

/** The return address to start with: the page's own, when Google would take it. */
export function returnFor(origin: string): string {
  const made = origin + returnPath;
  return returnProblem(made) ? "" : made;
}

/** Why Google would not take a return address, or "". */
export function returnProblem(address: string): string {
  let u: URL;
  try {
    u = new URL(address);
  } catch {
    return "Write the whole address, starting with https://.";
  }
  if (u.protocol !== "https:" && !(u.protocol === "http:" && u.hostname === "localhost")) return "Google takes only an https:// address, or http://localhost.";
  if (u.pathname !== returnPath || u.search || u.hash) return `It ends with ${returnPath}.`;
  return "";
}

/**
 * Where a browser Google sent back goes on to when the phone app started the
 * sign-in: the app's own address with what Google sent, and nothing else of
 * the address. "" when the page finishes the sign-in itself.
 */
export function backToApp(path: string, search: string): string {
  if (path.replace(/\/$/, "") !== returnPath) return "";
  const got = new URLSearchParams(search);
  if (!(got.get("state") ?? "").startsWith("app.")) return "";
  const on = new URLSearchParams();
  for (const name of ["state", "code", "error"]) {
    const value = got.get(name);
    if (value) on.set(name, value);
  }
  return `keystone://google?${on.toString()}`;
}
