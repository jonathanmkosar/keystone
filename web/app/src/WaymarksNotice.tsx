// The notice on the home screen when Waymarks no longer knows a token
// Keystone keeps for it, or does not answer (decision 1018). Without it a
// revoked token stops recall and the memory pass with no word on any
// screen, since a chat carries on when its knowledge store is unavailable.
// It reads GET /api/v1/knowledge/waymarks/tokens, whose answer the server
// keeps for knowledge.waymarks_token_check_every, and is drawn as the
// Operations notice beside it is. docs/architecture/wiki-jobs.md has the
// server's side.

import { useEffect, useState } from "react";
import { Link } from "react-router";
import { ApiError, call } from "./api";
import { Icon } from "./Icon";
import { noticeWords, type Tokens } from "./waymarksTokens";
import "./operations.css";

/** Reads how each Waymarks token Keystone keeps stands. */
export async function readTokens(): Promise<Tokens> {
  const got = (await call("GET", "/api/v1/knowledge/waymarks/tokens")) as Partial<Tokens> | undefined;
  if (!got || !Array.isArray(got.tokens)) throw new ApiError("not-ready", 200);
  return { tokens: got.tokens, refused: got.refused ?? 0, unreachable: Boolean(got.unreachable), at: got.at };
}

/** The notice, or nothing while every token is known or the server cannot say. */
export function WaymarksNotice() {
  const [tokens, setTokens] = useState<Tokens | undefined>(undefined);
  useEffect(() => {
    let live = true;
    readTokens().then(
      (t) => live && setTokens(t),
      () => {
        // The home screen stands without it.
      },
    );
    return () => {
      live = false;
    };
  }, []);
  const n = noticeWords(tokens);
  if (!n) return null;
  return (
    <section className="ops-notice is-bad" aria-label="Your wiki" role="status">
      <div className="ops-notice-head">
        <Icon name="alert" size={16} />
        <span className="ops-over">{n.head}</span>
      </div>
      <ul className="ops-notice-list">
        {n.lines.map((l) => (
          <li key={l}>{l}</li>
        ))}
      </ul>
      {n.reconnect && (
        <Link to="/scheduled?wiki=connect" className="ops-notice-link">
          Connect Waymarks again
        </Link>
      )}
    </section>
  );
}
