// Settings → Shared links (P10-04): every share link the person has made,
// the newest first, with what it shows, when it was made, how often it was
// opened and whether it still opens, and Turn off. There is no settings
// mockup, so the screen is provisional. docs/architecture/share.md.

import { useEffect, useState } from "react";
import { Link } from "react-router";
import { ApiError } from "./api";
import { Icon } from "./Icon";
import { Brief } from "./Info"; // a short line, the rest behind an i (decision 1089)
import { allLinks, dayOf, linkLine, revokeLink, stateWords, type ShareLink } from "./share";
import "./share.css";

type Listed = { kind: "loading" } | { kind: "failed" } | { kind: "ready"; links: ShareLink[] };

function LinkRow({ link, onChanged, onSignedOut }: { link: ShareLink; onChanged: (l: ShareLink) => void; onSignedOut: () => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  // Turning a link off cannot be undone, so it is asked once, in the row.
  const [asking, setAsking] = useState(false);

  async function turnOff() {
    setAsking(false);
    setBusy(true);
    setError("");
    try {
      onChanged(await revokeLink(link.id));
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError("The link could not be turned off. Check that the server is running.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="set-item" data-link={link.id}>
      <div className="set-item-main">
        <Link to={`/chats/${link.chat_id}`} className="set-item-title share-chat-title">
          {link.chat_title || "An untitled chat"}
        </Link>
        <span className="set-hint">
          {linkLine(link)}
          {link.last_viewed && ` · last opened ${dayOf(link.last_viewed)}`}
        </span>
        {link.reason && <span className="set-hint">{link.reason}</span>}
        {error && (
          <span className="form-error" role="alert">
            {error}
          </span>
        )}
      </div>
      <div className="set-control">
        {/* An open link says so in its line ("opens until"); a tag here read as a button. */}
        {link.state !== "open" && <span className="set-pill">{stateWords[link.state]}</span>}
        {link.state !== "revoked" &&
          (asking ? (
            <span className="share-confirm" role="group" aria-label="Turn this link off">
              <span className="set-hint">Turn this link off? It cannot be turned on again.</span>
              <span className="set-row">
                <button type="button" className="button button-danger set-small" onClick={() => void turnOff()}>
                  Turn off
                </button>
                {/* The focus lands on Keep, so a second press of Enter does not turn the link off. */}
                <button type="button" className="button set-small" autoFocus onClick={() => setAsking(false)}>
                  Keep
                </button>
              </span>
            </span>
          ) : (
            <button type="button" className="button set-small" disabled={busy} onClick={() => setAsking(true)}>
              Turn off
            </button>
          ))}
      </div>
    </div>
  );
}

export function ShareSettings({ onSignedOut }: { onSignedOut: () => void }) {
  const [listed, setListed] = useState<Listed>({ kind: "loading" });
  const [turn, setTurn] = useState(0);

  useEffect(() => {
    let live = true;
    allLinks().then(
      (links) => live && setListed({ kind: "ready", links }),
      (e: unknown) => {
        if (!live) return;
        if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
        else setListed({ kind: "failed" });
      },
    );
    return () => {
      live = false;
    };
    // onSignedOut is the same function for the life of the screen.
  }, [turn]);

  return (
    <section className="set-section">
      <div className="set-section-head">
        <h2 className="set-heading">Shared links</h2>
        <Brief
          title="Shared links"
          short="A shared link lets anyone who has it read that one chat."
          more={[
            "Make one with Share at the top of a chat. It is shown once, when it is made.",
            "Turn off a link you no longer want. Whoever opens it is told so.",
            "Incognito chats, and chats that hold content from a sensitive space, are never shared.",
            <>
            How long a new link opens, and whether images and artifacts show, are in <Link to="/settings/chats">Chats and styles</Link>, under Advanced.
          </>,
          ]}
        />
      </div>
      {listed.kind === "loading" && (
        <p className="quiet" aria-busy="true">
          Loading.
        </p>
      )}
      {listed.kind === "failed" && (
        <div className="set-stack">
          <p className="quiet">The links could not be read. Check that the server is running.</p>
          <div>
            <button type="button" className="button" onClick={() => setTurn((n) => n + 1)}>
              <Icon name="retry" size={16} />
              Try again
            </button>
          </div>
        </div>
      )}
      {listed.kind === "ready" && listed.links.length === 0 && <p className="quiet">No shared links yet.</p>}
      {listed.kind === "ready" && listed.links.length > 0 && (
        <div className="set-card">
          {listed.links.map((l) => (
            <LinkRow
              key={l.id}
              link={l}
              onSignedOut={onSignedOut}
              onChanged={(got) => setListed((s) => (s.kind === "ready" ? { ...s, links: s.links.map((x) => (x.id === got.id ? got : x)) } : s))}
            />
          ))}
        </div>
      )}
    </section>
  );
}
