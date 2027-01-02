// Waymarks in Settings, Connectors (decision 1131), beside Google and in its
// shape: the admin turns it on once, and here each person says whether their
// memory is kept in a Waymarks of their own. Going back to Keystone's own
// memory deletes nothing in either. docs/architecture/knowledge-waymarks.md.

import { useEffect, useState } from "react";
import { ApiError, call, setSetting } from "./api";
import { Icon } from "./Icon";
import { Brief } from "./Info"; // a short line, the rest behind an i (decision 1089)
import { ownRoute, ownState, ownWords, type OwnState } from "./waymarksOwn";

function said(e: unknown, fallback: string): string {
  if (e instanceof ApiError && e.said) return e.said;
  if (e instanceof ApiError && e.kind === "not-ready") return "The server did not answer. Check that it is running.";
  return fallback;
}

export function WaymarksSettings({ onSignedOut }: { onSignedOut: () => void }) {
  const [state, setState] = useState<OwnState | null>(null);
  const [failed, setFailed] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  useEffect(() => {
    let live = true;
    call("GET", ownRoute).then(
      (got) => live && setState(ownState(got)),
      (e) => {
        if (!live) return;
        if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
        else setFailed(true);
      },
    );
    return () => {
      live = false;
    };
    // onSignedOut is the same function for the life of the screen.
  }, []);

  async function run(change: () => Promise<OwnState>, done: string, fallback: string) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      setState(await change());
      setNotice(done);
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(said(e, fallback));
    } finally {
      setBusy(false);
    }
  }

  const use = () => run(async () => ownState(await call("POST", ownRoute)), "Your memory is kept in your Waymarks now.", "Waymarks could not be started. Your memory is as it was.");
  const leave = () =>
    run(
      async () => {
        await setSetting("knowledge.adapter", "built-in");
        return ownState(await call("GET", ownRoute));
      },
      "Keystone's own memory is used now. Your Waymarks is kept as it is.",
      "Your memory could not be changed.",
    );

  const words = state && ownWords(state);
  return (
    <section className="set-section" data-section="waymarks">
      <div className="set-section-head">
        <h2 className="set-heading">Waymarks</h2>
        <Brief
          title="Waymarks"
          short="Keep your memory in a wiki of your own, run here by Keystone."
          more={[
            "It opens inside Keystone, with no second sign-in.",
            "What Keystone remembers now stays where it is. Memory offers to send it across.",
            "You can go back to Keystone's own memory at any time. Nothing in either is deleted.",
            "Its pages are plain files on this computer, which Keystone does not encrypt.",
          ]}
        />
      </div>
      {!state && !failed && (
        <p className="quiet" aria-busy="true">
          Loading.
        </p>
      )}
      {failed && <p className="quiet">Your Waymarks could not be read. Check that the server is running.</p>}
      {state && words && (
        <div className="set-card set-stack">
          <div className="set-row">
            <span className={words.good ? "set-pill is-ok" : "set-pill"}>{words.pill}</span>
          </div>
          <p className="google-line">{words.line}</p>
          <div className="set-row">
            {words.act === "use" && (
              <button type="button" className="button button-primary" disabled={busy} onClick={() => void use()}>
                <Icon name="plug" size={16} />
                {busy ? "Starting yours" : "Use Waymarks"}
              </button>
            )}
            {words.act === "admin" && (
              <a className="button set-small" href="/admin/waymarks">
                Turn it on as the admin
              </a>
            )}
            {state.open && (
              <a className="button" href={state.open}>
                <Icon name="open" size={16} />
                Open Waymarks
              </a>
            )}
            {words.act === "leave" && (
              <button type="button" className="button set-small" disabled={busy} onClick={() => void leave()}>
                Use Keystone's own memory
              </button>
            )}
          </div>
          {notice && (
            <p className="set-hint" role="status">
              {notice}
            </p>
          )}
          {error && (
            <p className="form-error" role="alert">
              {error}
            </p>
          )}
        </div>
      )}
    </section>
  );
}
