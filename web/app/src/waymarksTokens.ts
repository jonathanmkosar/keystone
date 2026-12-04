// What Keystone says when Waymarks no longer knows a token Keystone keeps
// for it (decision 1018): the notice on the home screen, and the words of
// the wiki upkeep fold on the Scheduled screen. The server asks Waymarks
// who each token is (GET /api/v1/knowledge/waymarks/tokens,
// docs/architecture/wiki-jobs.md); nothing here touches the page or the
// network, so it is tested as it is. No token is ever sent to the page.

/** One token Keystone keeps, as Waymarks answered for it. */
export type TokenState = {
  /** reader, intake or embedder, or a wiki job's name. */
  name: string;
  title: string;
  secret: string;
  state: "known" | "refused" | "unreachable";
};

/** The server's answer. */
export type Tokens = { tokens: TokenState[]; refused: number; unreachable: boolean; at?: string };

/** The tokens Waymarks refused. */
export function refusedTokens(t: Tokens | undefined): TokenState[] {
  return t ? t.tokens.filter((x) => x.state === "refused") : [];
}

/** What does not work while a token is refused, in a sentence. */
export function stops(t: TokenState): string {
  switch (t.name) {
    case "reader":
      return "Keystone cannot read your wiki, so chats recall nothing from it.";
    case "intake":
      return "Keystone cannot save what it learns to your wiki.";
    case "embedder":
      return "Search by meaning has stopped: new and changed pages get no vector.";
  }
  return `${t.title} cannot run.`;
}

/** The notice on the home screen: nothing while every token is known. */
export type Notice = {
  head: string;
  lines: string[];
  /** Connect Waymarks, on Scheduled, mends it. False when Waymarks did not answer. */
  reconnect: boolean;
};

export function noticeWords(t: Tokens | undefined): Notice | null {
  const refused = refusedTokens(t);
  if (refused.length > 0) {
    return {
      head: refused.length === 1 ? "Waymarks no longer knows a token Keystone keeps" : `Waymarks no longer knows ${refused.length} tokens Keystone keeps`,
      lines: refused.map(stops),
      reconnect: true,
    };
  }
  if (t?.unreachable) {
    return {
      head: "Your wiki cannot be reached",
      lines: ["Waymarks did not answer, so chats recall nothing from your wiki and nothing new is saved to it. Keystone looks again by itself."],
      reconnect: false,
    };
  }
  return null;
}

/** The folded row's state while a token is refused: "1 token refused". Empty when none is. */
export function refusedFold(refused: readonly TokenState[]): string {
  if (refused.length === 0) return "";
  return `${refused.length} ${refused.length === 1 ? "token" : "tokens"} refused`;
}

/** The sentence beside Connect Waymarks again, in the open fold. Empty when no token is refused. */
export function refusedWords(refused: readonly TokenState[]): string {
  if (refused.length === 0) return "";
  if (refused.length === 1) return `Waymarks no longer knows a token Keystone keeps. ${stops(refused[0])} Connecting again gives it a new one.`;
  return `Waymarks no longer knows ${refused.length} tokens Keystone keeps. ${refused.map(stops).join(" ")} Connecting again gives each a new one.`;
}

/** What the setup's form says of the refused tokens, before its own words. */
export function refusedSetupWords(refused: readonly TokenState[]): string {
  if (refused.length === 0) return "";
  const names = refused.map((r) => r.title).join(", ");
  if (refused.length === 1) return `Waymarks refused the token Keystone keeps for: ${names}. Paste an administrator's Waymarks token, and Keystone issues a new one and keeps it in your vault.`;
  return `Waymarks refused the tokens Keystone keeps for: ${names}. Paste an administrator's Waymarks token, and Keystone issues a new one for each and keeps it in your vault.`;
}
