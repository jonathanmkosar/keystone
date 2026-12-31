// What the agent did, with how to undo it (P23-02, docs/architecture/undo.md):
// under the reply that did it, and all of it on the Today page's Done tab.
// There is no mockup, so it is provisional.

import { useEffect, useState } from "react";
import { Link } from "react-router";
import { ApiError } from "./api";
import { byDay, didWords, underReply, withThing, type Thing } from "./doneWords";
import { listDone, undoThing } from "./doneCalls";
import { Icon } from "./Icon";
import { Info } from "./Info";
import { said } from "./Money";
import { longDay } from "./todayWords";
import "./done.css";

/** Undo, at one press, or at two when it tells other people. */
function UndoButton({ thing, onUndone, onSignedOut }: { thing: Thing; onUndone?: (t: Thing) => void; onSignedOut?: () => void }) {
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function undo() {
    setBusy(true);
    setError("");
    try {
      const got = await undoThing(thing.id); // on a line of its own: onUndone?.(…) would skip it with no onUndone
      onUndone?.(got);
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut?.();
      setError(said(e, "It was not undone. Try again."));
    }
    setAsking(false);
    setBusy(false);
  }
  return (
    <span className="done-acts">
      {error && (
        <span className="done-under" role="alert">
          {error}
        </span>
      )}
      {asking ? (
        <>
          <span className="done-under">{thing.says}</span>
          <button type="button" className="button" disabled={busy} onClick={() => void undo()}>
            Undo
          </button>
          <button type="button" className="button" disabled={busy} onClick={() => setAsking(false)}>
            Keep it
          </button>
        </>
      ) : (
        <button type="button" className="button" title={thing.says} aria-label={`Undo: ${thing.did}`} disabled={busy} onClick={() => (thing.tells ? setAsking(true) : void undo())}>
          Undo
        </button>
      )}
    </span>
  );
}

function Row({ thing, page, onUndone, onSignedOut }: { thing: Thing; page?: boolean; onUndone?: (t: Thing) => void; onSignedOut?: () => void }) {
  return (
    <li className={thing.state === "undone" ? "done-row is-undone" : "done-row"}>
      {!page && <Icon name="check" size={16} />}
      <span className="done-words">
        <span className="done-did">{didWords(thing)}</span>
        {thing.state === "undone" && <span className="done-under">Undone. {thing.says}</span>}
        {page && thing.chat_title && (
          <Link className="today-link" to={`/chats/${thing.chat_id}`}>
            {thing.chat_title}
          </Link>
        )}
      </span>
      {thing.state === "can" && <UndoButton thing={thing} onUndone={onUndone} onSignedOut={onSignedOut} />}
      {thing.state === "cannot" && <Info title="Why there is no Undo" points={[thing.says]} />}
    </li>
  );
}

/** What one reply did. Nothing for a reply that changed nothing. */
export function DoneUnder({ things, turnId }: { things: Thing[]; turnId: string | undefined }) {
  const mine = underReply(things, turnId);
  if (mine.length === 0) return null;
  return (
    <ul className="done-list" aria-label="What this reply did">
      {mine.map((t) => (
        <Row key={t.id} thing={t} />
      ))}
    </ul>
  );
}

/** Everything that was done, newest first. */
export function DoneList({ onSignedOut }: { onSignedOut: () => void }) {
  const [things, setThings] = useState<Thing[]>();
  const [next, setNext] = useState(0);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  async function read(before: number) {
    setBusy(true);
    setError("");
    try {
      const p = await listDone("", before);
      setThings((had) => (before ? [...(had ?? []), ...p.things] : p.things));
      setNext(p.next ?? 0);
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      setError(said(e, "What was done could not be read."));
    }
    setBusy(false);
  }
  useEffect(() => void read(0), []); // eslint-disable-line react-hooks/exhaustive-deps
  if (!things) return error ? <p className="set-error" role="alert">{error}</p> : <p className="quiet" role="status">Reading what was done…</p>;
  return (
    <>
      {error && <p className="set-error" role="alert">{error}</p>}
      {things.length === 0 && <div className="set-card set-empty">Nothing yet. What a chat changes for you is listed here.</div>}
      {byDay(things).map((d) => (
        <section key={d.day} className="today-part">
          <h2 className="set-subheading">{longDay(d.day)}</h2>
          <ul className="set-card money-list">
            {d.things.map((t) => (
              <Row key={t.id} thing={t} page onUndone={(got) => setThings((had) => had && withThing(had, got))} onSignedOut={onSignedOut} />
            ))}
          </ul>
        </section>
      ))}
      {next > 0 && (
        <button type="button" className="button" disabled={busy} onClick={() => void read(next)}>
          Earlier
        </button>
      )}
    </>
  );
}
