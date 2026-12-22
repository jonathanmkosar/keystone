// A person's side of the admin's connectors (P7-10): on Settings →
// Connectors, the admin's connectors they get, below their own, by name and
// state; on Operations, the state and use of every connector they have.
// They change none of the admin's: they switch one off in a chat from the
// tools menu, and set each tool's policy on Approvals. Drawn from the
// settings screens and Operations with the tokens (design/README.md);
// provisional on the settings mockups (P1-07).
// docs/architecture/connectors.md, "The admin's connectors".

import { useEffect, useState } from "react";
import { ApiError } from "./api";
import { Icon } from "./Icon";
import { Brief } from "./Info"; // a short line, the rest behind an i (decision 1089)
import { readConnectorsView, type ConnectorsView, type SharedRow } from "./sharedConnectorsCalls";
import { backWords, connectorStateWords } from "./sharedConnectorWords";
import "./admin-connectors.css";

function StatePill({ state, enabled }: { state: string; enabled: boolean }) {
  const w = connectorStateWords(state, enabled);
  return <span className={`ops-pill${w.tone === "idle" ? "" : ` is-${w.tone}`}`}>{w.text}</span>;
}

function useView(turn: number, onSignedOut?: () => void) {
  const [view, setView] = useState<{ kind: "loading" } | { kind: "failed" } | { kind: "ready"; view: ConnectorsView }>({ kind: "loading" });
  useEffect(() => {
    let live = true;
    readConnectorsView().then(
      (v) => live && setView({ kind: "ready", view: v }),
      (e) => {
        if (!live) return;
        if (e instanceof ApiError && e.kind === "signed-out") onSignedOut?.();
        setView((s) => (s.kind === "ready" ? s : { kind: "failed" }));
      },
    );
    return () => {
      live = false;
    };
    // onSignedOut is the same function for the life of the screen.
  }, [turn]);
  return view;
}

function SharedCard({ r, now }: { r: SharedRow; now: number }) {
  const back = backWords(r.state, r.back, now);
  return (
    <div className="set-item">
      <div className="set-item-main">
        <p className="sc-name">
          <strong>{r.label}</strong> <span className="ops-tag">{r.for === "you" ? "for you" : "for everyone"}</span> <StatePill state={r.state} enabled={r.enabled} />
        </p>
        <p className="set-hint">
          {r.name}
          {r.enabled && back && ` · ${back}`}
          {` · ${r.calls} call${r.calls === 1 ? "" : "s"} of yours this month`}
          {r.outside ? " · its results are outside content" : ""}
        </p>
        {r.tools.length > 0 && (
          <ul className="sc-tools" aria-label={`${r.label}'s tools`}>
            {r.tools.map((t) => (
              <li key={t.name}>
                <code>{t.name}</code> <span className="quiet">{t.read_only ? "reads" : "changes"}</span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}

/** Settings → Connectors: the admin's connectors the person gets, below their own. */
export function SharedConnectors({ onSignedOut }: { onSignedOut: () => void }) {
  const [turn, setTurn] = useState(0);
  const view = useView(turn, onSignedOut);
  const now = Date.now();
  if (view.kind === "ready" && view.view.shared.length === 0) return null;
  return (
    <section className="set-section" aria-label="From the admin">
      <div className="set-section-head">
        <h2 className="set-heading">From the admin</h2>
        <Brief
          title="From the admin"
          short="Connectors the admin set up for everyone, or for you."
          more={[
            "You cannot change them, but you can switch one off in a chat from the tools menu.",
            "Set each of their tools to always, ask or never on Approvals.",
            "Their limits are shared by everyone here, so one may be out of calls for a while.",
          ]}
        />
      </div>
      {view.kind === "loading" && (
        <p className="quiet" aria-busy="true">
          Loading.
        </p>
      )}
      {view.kind === "failed" && (
        <div className="set-stack">
          <p className="quiet">The admin's connectors could not be read.</p>
          <div>
            <button type="button" className="button" onClick={() => setTurn((n) => n + 1)}>
              <Icon name="retry" size={16} />
              Try again
            </button>
          </div>
        </div>
      )}
      {view.kind === "ready" && (
        <div className="set-card">
          {view.view.shared.map((r) => (
            <SharedCard key={r.name} r={r} now={now} />
          ))}
        </div>
      )}
    </section>
  );
}

/** Operations: the state and use of every connector the person has. read changes when the page reads again. */
export function ConnectorsWatch({ read }: { read: number }) {
  const view = useView(read);
  if (view.kind !== "ready" || view.view.own.length + view.view.shared.length === 0) return null;
  const now = Date.now();
  const { own, shared } = view.view;
  return (
    <section className="ops-section" aria-label="Connectors">
      <h2 className="ops-over">Connectors</h2>
      <div className="set-card ops-table-wrap" tabIndex={0} role="region" aria-label="Connectors, a table">
        <table className="ops-table">
          <thead>
            <tr>
              <th>Connector</th>
              <th>Whose</th>
              <th>State</th>
              <th>Your calls this month</th>
            </tr>
          </thead>
          <tbody>
            {own.map((c) => (
              <tr key={`own-${c.name}`}>
                <td className="ops-name">{c.label || c.name}</td>
                <td>Yours</td>
                <td>
                  {!c.enabled ? (
                    <span className="ops-pill">Off</span>
                  ) : c.problem ? (
                    <>
                      <span className="ops-pill is-bad">Not reached</span> <span className="ops-small">{c.problem}</span>
                    </>
                  ) : (
                    <span className="ops-pill is-ok">{c.listed ? "Ready" : "Not reached yet"}</span>
                  )}
                </td>
                <td className="ops-mono">Not counted</td>
              </tr>
            ))}
            {shared.map((r) => (
              <tr key={`shared-${r.name}`}>
                <td className="ops-name">{r.label}</td>
                <td>The admin's, {r.for === "you" ? "for you" : "for everyone"}</td>
                <td>
                  <StatePill state={r.state} enabled={r.enabled} /> <span className="ops-small">{r.enabled ? backWords(r.state, r.back, now) : ""}</span>
                </td>
                <td className="ops-mono">{r.calls}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className="ops-small">The admin's connectors are counted for everyone on this Keystone together. Change your own in Settings, under Connectors.</p>
    </section>
  );
}
