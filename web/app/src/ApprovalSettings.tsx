// The Approvals settings screen (P7-02): each tool a turn may use, with the
// person's policy for it: always, ask or never. Every call is in api.ts.
// What no policy can change is said on the screen: once the chat has read
// outside content, a tool that changes something runs on Always only when
// Keystone's review of the step clears it (P10-31), and asks otherwise.
// Since decision 1083 a connector's tools are shown together, with one
// control that sets every one of them at once (policyGroups.ts).

import { useEffect, useState } from "react";
import { ApiError, listToolPolicies, resetToolPolicy, setToolPolicy, type ToolPolicy } from "./api";
import { Icon } from "./Icon";
import { outsideNote } from "./approvalWords";
import { artifactTools } from "./artifacts";
import { groupNote, groupPolicy, policyGroups, toChange } from "./policyGroups";
import { firstSentence, toolLabel } from "./steps";
import "./approval.css";

const policyWords: Record<string, string> = {
  always: "Always",
  ask: "Ask",
  never: "Never",
};

function kind(t: ToolPolicy): string {
  // The artifact tools write only to the person's own artifacts, a new
  // version each time, so they run as tools that only read do (P9-03,
  // decision 0420).
  const acts = artifactTools.has(t.name) && t.name !== "read_artifact" ? "Writes only to your artifacts in Keystone, keeping every version." : t.read_only ? "Only reads." : "Changes something.";
  const from = t.inside ? "Its result is Keystone's own." : "Its result can be outside content.";
  return `${acts} ${from}`;
}

function ToolRow({ tool, policies, onChanged, onSignedOut }: { tool: ToolPolicy; policies: string[]; onChanged: (t: ToolPolicy) => void; onSignedOut: () => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const id = `policy-${tool.name}`;
  // The chat's own words for the tool (steps.ts), with its name as a quiet
  // line under them; a tool they do not cover, such as a connector's, is its name.
  const label = toolLabel(tool.name);

  async function run(change: () => Promise<ToolPolicy>) {
    setBusy(true);
    setError("");
    try {
      onChanged(await change());
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError("The policy could not be changed. Check that the server is running.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="set-item" data-tool={tool.name}>
      <div className="set-item-main">
        <label className="set-item-title" htmlFor={id}>
          {label || <span className="set-mono">{tool.name}</span>}
        </label>
        {label && <span className="set-hint set-mono">{tool.name}</span>}
        <span className="set-hint">
          {kind(tool)} {firstSentence(tool.description)}
        </span>
        {tool.reaches_others && (
          <span className="set-pills">
            <span className="set-pill">Asks every time it sends to or tells other people, whatever is set here</span>
          </span>
        )}
        {error && (
          <span className="form-error" role="alert">
            {error}
          </span>
        )}
      </div>
      <div className="set-control">
        <select id={id} className="input policy-select" value={tool.policy} disabled={busy} onChange={(e) => void run(() => setToolPolicy(tool.name, e.target.value))}>
          {policies.map((p) => (
            <option key={p} value={p}>
              {policyWords[p] ?? p}
            </option>
          ))}
        </select>
        {tool.overridden ? (
          <button type="button" className="set-reset" disabled={busy} onClick={() => void run(() => resetToolPolicy(tool.name))}>
            Reset to default: {policyWords[tool.default] ?? tool.default}
          </button>
        ) : (
          <span className="set-hint">Default</span>
        )}
      </div>
    </div>
  );
}

function ConnectorGroup({
  connector,
  tools,
  policies,
  onChanged,
  onSignedOut,
}: {
  connector: string;
  tools: ToolPolicy[];
  policies: string[];
  onChanged: (t: ToolPolicy) => void;
  onSignedOut: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const now = groupPolicy(tools);
  const id = `policy-group-${connector}`;

  async function setAll(policy: string) {
    setBusy(true);
    setError("");
    try {
      // One at a time, through the route each tool is set by, so each is
      // in the audit log as its own change.
      for (const t of toChange(tools, policy)) onChanged(await setToolPolicy(t.name, policy));
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError("Not every tool could be set. Check that the server is running, then try again.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="set-card policy-group" data-connector={connector}>
      <div className="set-item">
        <div className="set-item-main">
          <label className="set-item-title" htmlFor={id}>
            {connector}
          </label>
          <span className="set-hint">{groupNote(connector, tools.length, now)}</span>
          {tools.some((t) => t.reaches_others) && (
            <span className="set-pills">
              <span className="set-pill">Asks every time it sends to or tells other people, whatever is set here</span>
            </span>
          )}
          {error && (
            <span className="form-error" role="alert">
              {error}
            </span>
          )}
        </div>
        <div className="set-control">
          <select id={id} className="input policy-select" value={now} disabled={busy} onChange={(e) => void setAll(e.target.value)}>
            {now === "mixed" && (
              <option value="mixed" disabled>
                Some of each
              </option>
            )}
            {policies.map((p) => (
              <option key={p} value={p}>
                {policyWords[p] ?? p}
              </option>
            ))}
          </select>
          <span className="set-hint">All its tools</span>
        </div>
      </div>
      <details className="policy-fold">
        <summary>
          Each of its {tools.length} {tools.length === 1 ? "tool" : "tools"}
        </summary>
        {tools.map((t) => (
          <ToolRow key={t.name} tool={t} policies={policies} onSignedOut={onSignedOut} onChanged={onChanged} />
        ))}
      </details>
    </div>
  );
}

export function ApprovalSettings({ onSignedOut }: { onSignedOut: () => void }) {
  const [state, setState] = useState<{ kind: "loading" } | { kind: "failed" } | { kind: "ready"; tools: ToolPolicy[]; policies: string[] }>({ kind: "loading" });
  const [turn, setTurn] = useState(0);

  useEffect(() => {
    let live = true;
    listToolPolicies().then(
      (got) => live && setState({ kind: "ready", ...got }),
      (e) => {
        if (!live) return;
        if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
        else setState({ kind: "failed" });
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
        <h2 className="set-heading">Each tool</h2>
        <p className="set-note">
          What Keystone may do without asking you, in every chat, task and scheduled run. Always runs a tool without asking, Ask shows you a card first, and Never keeps the tool from the model. A connector's tools are set all at once, or one by one under it. {outsideNote}
        </p>
      </div>
      {state.kind === "loading" && (
        <p className="quiet" aria-busy="true">
          Loading.
        </p>
      )}
      {state.kind === "failed" && (
        <div className="set-stack">
          <p className="quiet">The tools could not be read. Check that the server is running.</p>
          <div>
            <button type="button" className="button" onClick={() => setTurn((n) => n + 1)}>
              <Icon name="retry" size={16} />
              Try again
            </button>
          </div>
        </div>
      )}
      {state.kind === "ready" &&
        policyGroups(state.tools).map((g) => {
          const changed = (got: ToolPolicy) => setState((s) => (s.kind === "ready" ? { ...s, tools: s.tools.map((x) => (x.name === got.name ? got : x)) } : s));
          if (g.connector !== "")
            return <ConnectorGroup key={g.connector} connector={g.connector} tools={g.tools} policies={state.policies} onSignedOut={onSignedOut} onChanged={changed} />;
          return (
            <div key="" className="set-stack">
              <h3 className="set-subheading">Keystone's own tools</h3>
              <div className="set-card">
                {g.tools.map((t) => (
                  <ToolRow key={t.name} tool={t} policies={state.policies} onSignedOut={onSignedOut} onChanged={changed} />
                ))}
              </div>
            </div>
          );
        })}
    </section>
  );
}
