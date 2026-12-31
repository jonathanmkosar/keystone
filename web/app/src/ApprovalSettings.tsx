// The Approvals settings screen (P7-02): each tool a turn may use, with the
// person's policy for it: always, ask or never. Every call is in api.ts.
// What no policy can change is said on the screen: once the chat has read
// outside content, a tool that changes something runs on Always only when
// Keystone's review of the step clears it (P10-31), and asks otherwise.
// Since decision 1083 a connector's tools are shown together, with one
// control that sets every one of them at once (policyGroups.ts); since
// decision 1085 Keystone's own tools are a group the same way, the tools
// can be searched, and Allow all sets every tool to always at once.

import { useEffect, useState } from "react";
import { ApiError, listToolPolicies, resetToolPolicy, setToolPolicy, type ToolPolicy } from "./api";
import { Icon } from "./Icon";
import { shortLine, shortSummary } from "./briefWords";
import { Brief, Info } from "./Info"; // a short line, the rest behind an i (decision 1089)
import { stillAsks } from "./approvalWords";
import { artifactTools } from "./artifacts";
import { allowAllTargets, choices, groupCounts, groupNote, groupPolicy, matches, policyGroups, shownPolicy, toChange } from "./policyGroups";
import { toolLabel } from "./steps";
import "./approval.css";

const policyWords: Record<string, string> = {
  always: "Always",
  request: "On request",
  ask: "Ask",
  never: "Never",
};

/** Sets a tool to one choice. "On request" is no policy of its own: the person's is taken back. */
function choose(name: string, choice: string): Promise<ToolPolicy> {
  return choice === "request" ? resetToolPolicy(name) : setToolPolicy(name, choice);
}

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
  const label = tool.title || toolLabel(tool.name);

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
    <div className="set-item policy-tool" data-tool={tool.name}>
      <div className="set-item-main">
        <span className="info-line">
          <label className="set-item-title" htmlFor={id}>
            {label || <span className="set-mono">{tool.name}</span>}
          </label>
          <Info
            title={label || tool.name}
            points={[tool.summary || shortSummary(tool.description), kind(tool)].filter((p) => p !== "")}
            facts={[
              { label: "Tool", value: tool.name },
              { label: "From", value: tool.connector || "Keystone" },
              ...(tool.reaches_others ? [{ label: "Asks", value: "When it reaches somebody you did not name" }] : []),
            ]}
          />
        </span>
        <span className="set-hint">{tool.summary || shortLine(tool.description)}</span>
        {tool.reaches_others && (
          <span className="set-pills">
            <span className="set-pill">Asks before it reaches somebody you did not name</span>
          </span>
        )}
        {error && (
          <span className="form-error" role="alert">
            {error}
          </span>
        )}
      </div>
      <div className="set-control">
        <select id={id} className="input policy-select" value={shownPolicy(tool)} disabled={busy} onChange={(e) => void run(() => choose(tool.name, e.target.value))}>
          {choices([tool], policies).map((p) => (
            <option key={p} value={p}>
              {policyWords[p] ?? p}
            </option>
          ))}
        </select>
        {tool.overridden ? (
          <button type="button" className="set-reset" disabled={busy} onClick={() => void run(() => resetToolPolicy(tool.name))}>
            Reset to default: {policyWords[tool.by_request ? "request" : tool.default] ?? tool.default}
          </button>
        ) : null}
      </div>
    </div>
  );
}

/** The name a group is shown by. */
function groupTitle(connector: string): string {
  return connector === "" ? "Keystone's own tools" : connector;
}

/** The line under a group's control. */
function groupLine(connector: string, tools: ToolPolicy[], now: string): string {
  if (connector !== "") return groupNote(connector, tools.length, now);
  const held = tools.filter((t) => t.no_always).length;
  return `Sets all ${tools.length} at once${held > 0 ? `, but for ${held} that always ask` : ""}.`;
}

function PolicyGroupCard({
  connector,
  tools,
  shown,
  searching,
  policies,
  onChanged,
  onSignedOut,
}: {
  connector: string;
  tools: ToolPolicy[];
  /** The group's tools the search finds: all of them when nothing is searched. */
  shown: ToolPolicy[];
  searching: boolean;
  policies: string[];
  onChanged: (t: ToolPolicy) => void;
  onSignedOut: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const now = groupPolicy(tools.filter((t) => !t.no_always));
  const id = `policy-group-${connector || "keystone"}`;

  async function setAll(policy: string) {
    setBusy(true);
    setError("");
    try {
      // One at a time, through the route each tool is set by, so each is
      // in the audit log as its own change.
      for (const t of toChange(tools, policy)) onChanged(await choose(t.name, policy));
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
            {groupTitle(connector)}
          </label>
          <span className="set-hint">{groupCounts(tools)}</span>
          <span className="set-hint">{groupLine(connector, tools, now)}</span>
          {tools.some((t) => t.reaches_others) && (
            <span className="set-pills">
              <span className="set-pill">Asks before it reaches somebody you did not name</span>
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
            {choices(tools, policies).map((p) => (
              <option key={p} value={p}>
                {policyWords[p] ?? p}
              </option>
            ))}
          </select>
          <span className="set-hint">All its tools</span>
        </div>
      </div>
      {/* While a search runs the found tools are shown open; otherwise they wait in the fold. */}
      <details className="policy-fold" open={searching || undefined} key={searching ? "open" : "shut"}>
        <summary>{searching ? `${shown.length} of its ${tools.length} tools match` : `Each of its ${tools.length} ${tools.length === 1 ? "tool" : "tools"}`}</summary>
        {shown.map((t) => (
          <ToolRow key={t.name} tool={t} policies={policies} onSignedOut={onSignedOut} onChanged={onChanged} />
        ))}
      </details>
    </div>
  );
}

/** The button that sets every tool to Always, with one step to confirm it. */
function AllowAll({ tools, onChanged, onSignedOut }: { tools: ToolPolicy[]; onChanged: (t: ToolPolicy) => void; onSignedOut: () => void }) {
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [said, setSaid] = useState("");
  const targets = allowAllTargets(tools);

  async function run() {
    setBusy(true);
    setSaid("");
    let done = 0;
    try {
      for (const t of targets) {
        onChanged(await setToolPolicy(t.name, "always"));
        done++;
      }
      setSaid(`Done: ${done} ${done === 1 ? "tool is" : "tools are"} on Always.`);
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setSaid(`${done} of ${targets.length} were set before the server stopped answering. Try again to set the rest.`);
    } finally {
      setBusy(false);
      setAsking(false);
    }
  }

  return (
    <div className="set-card policy-allow-all">
      <div className="set-item">
        <div className="set-item-main">
          <span className="set-item-title">Allow all</span>
          <span className="set-hint">
            {targets.length === 0
              ? "Every tool that may run on Always already does."
              : asking
                ? `This sets ${targets.length} ${targets.length === 1 ? "tool" : "tools"} to Always, everywhere. A step that does not fit what you asked still asks, and so does money.`
                : `Sets every tool to Always in one go: ${targets.length} ${targets.length === 1 ? "is" : "are"} not on it yet.`}
          </span>
          {said && (
            <span className="set-hint" role="status">
              {said}
            </span>
          )}
        </div>
        <div className="set-control policy-allow-all-buttons">
          {asking ? (
            <>
              <button type="button" className="button button-primary" disabled={busy} onClick={() => void run()}>
                {busy ? "Setting…" : `Set ${targets.length} to Always`}
              </button>
              <button type="button" className="button" disabled={busy} onClick={() => setAsking(false)}>
                Cancel
              </button>
            </>
          ) : (
            <button type="button" className="button button-primary" disabled={targets.length === 0} onClick={() => setAsking(true)}>
              Allow all
            </button>
          )}
        </div>
      </div>
    </div>
  );
}

export function ApprovalSettings({ onSignedOut }: { onSignedOut: () => void }) {
  const [state, setState] = useState<{ kind: "loading" } | { kind: "failed" } | { kind: "ready"; tools: ToolPolicy[]; policies: string[] }>({ kind: "loading" });
  const [turn, setTurn] = useState(0);
  const [query, setQuery] = useState("");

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

  const changed = (got: ToolPolicy) => setState((s) => (s.kind === "ready" ? { ...s, tools: s.tools.map((x) => (x.name === got.name ? got : x)) } : s));
  const searching = query.trim() !== "";
  const found = (t: ToolPolicy) => matches({ ...t, label: `${t.title ?? ""} ${toolLabel(t.name)}` }, query);

  return (
    <section className="set-section">
      <div className="set-section-head">
        <h2 className="set-heading">Each tool</h2>
        <Brief
          title="What still asks, whatever is set here"
          short="What Keystone may do without asking you, in every chat, task and scheduled run."
          more={stillAsks}
        />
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
      {state.kind === "ready" && (
        <>
          <AllowAll tools={state.tools} onChanged={changed} onSignedOut={onSignedOut} />
          <input
            type="search"
            className="input policy-search"
            placeholder="Search tools and connectors"
            aria-label="Search tools and connectors"
            value={query}
            autoComplete="off"
            spellCheck={false}
            onChange={(e) => setQuery(e.target.value)}
          />
          {policyGroups(state.tools).map((g) => {
            const shown = g.tools.filter(found);
            if (searching && shown.length === 0 && !matches({ name: "", policy: "", connector: groupTitle(g.connector) }, query)) return null;
            return (
              <PolicyGroupCard
                key={g.connector || "keystone"}
                connector={g.connector}
                tools={g.tools}
                shown={searching && shown.length > 0 ? shown : g.tools}
                searching={searching}
                policies={state.policies}
                onSignedOut={onSignedOut}
                onChanged={changed}
              />
            );
          })}
          {searching && state.tools.every((t) => !found(t)) && !policyGroups(state.tools).some((g) => matches({ name: "", policy: "", connector: groupTitle(g.connector) }, query)) && (
            <p className="quiet">No tool or connector matches “{query.trim()}”.</p>
          )}
        </>
      )}
    </section>
  );
}
