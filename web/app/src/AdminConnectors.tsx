// The admin's connectors (P7-10): Providers → Connectors → General at
// /admin/connectors, A person → Connectors at
// /admin/people/{id}/connectors, and the Operations rows on the Install
// tab. Add a remote connector for everyone or for one person, its token
// written and never shown, its limits, its switch, and the general
// connectors switched off for one person (their connectors.general_off). A
// connector that runs a program is added from the command line only. Drawn
// from the settings screens and Operations with the tokens
// (design/README.md); provisional on the settings mockups (P1-07).
// docs/architecture/connectors.md, "The admin's connectors".

import { useCallback, useEffect, useState, type FormEvent, type ReactNode } from "react";
import { ApiError } from "./api";
import { changePersonSetting, listPersonSettings } from "./adminSettingsCalls";
import { Icon } from "./Icon";
import { Brief } from "./Info"; // a short line, the rest behind an i (decision 1089)
import { Mark } from "./Mark";
import {
  addAdminConnector,
  changeAdminConnector,
  checkAdminConnector,
  listAdminConnectors,
  removeAdminConnector,
  type AdminConnector,
  type Limits,
} from "./sharedConnectorsCalls";
import { againstWords, backWords, connectorStateWords, namesOf, usedPercent, withSwitch } from "./sharedConnectorWords";
import "./admin-settings.css";
import "./admin-connectors.css";
import "./operations.css";

const personPath = /^\/admin\/people\/([a-f0-9]{16})\/connectors\/?$/;
const generalOffKey = "connectors.general_off";

/** Whether a page path is one of the admin's connector screens. */
export function isAdminConnectorsPath(path: string): boolean {
  return path === "/admin/connectors" || personPath.test(path);
}

function said(e: unknown, fallback: string): string {
  if (e instanceof ApiError && e.said) return e.said;
  return fallback;
}

function StatePill({ state, enabled }: { state: string; enabled: boolean }) {
  const w = connectorStateWords(state, enabled);
  return <span className={`ops-pill${w.tone === "idle" ? "" : ` is-${w.tone}`}`}>{w.text}</span>;
}

function Frame({ children }: { children: ReactNode }) {
  return (
    <div className="as-page">
      <header className="as-head">
        <div className="brand">
          <Mark size={28} />
          <span className="wordmark">Keystone</span>
        </div>
        <div>
          <h1 className="as-title">Admin</h1>
          <p className="quiet as-note">This install and the people on it. The admin sees settings and numbers, never another person's chats, files, memory or keys.</p>
        </div>
        <nav className="set-tabs" aria-label="Admin sections">
          <a className="set-tab" href="/admin">
            Overview
          </a>
          <a className="set-tab" href="/admin/people">
            People
          </a>
          <a className="set-tab active" aria-current="page" href="/admin/connectors">
            Connectors
          </a>
          <a className="set-tab" href="/admin/settings">
            Settings
          </a>
        </nav>
      </header>
      <main className="settings as-main">{children}</main>
    </div>
  );
}

const noLimits: Limits = { per_minute: 0, per_hour: 0, per_day: 0, per_month: 0 };
const limitNames: [keyof Limits, string][] = [
  ["per_minute", "a minute"],
  ["per_hour", "an hour"],
  ["per_day", "a day"],
  ["per_month", "a month"],
];

function LimitFields({ value, onChange, disabled }: { value: Limits; onChange: (l: Limits) => void; disabled?: boolean }) {
  return (
    <div className="ac-limits">
      {limitNames.map(([key, words]) => (
        <label key={key} className="field">
          <span className="field-label">Calls {words}</span>
          <input
            className="input"
            type="number"
            min={0}
            inputMode="numeric"
            disabled={disabled}
            value={value[key] || ""}
            placeholder="No limit"
            onChange={(e) => onChange({ ...value, [key]: Math.max(0, Math.floor(Number(e.target.value) || 0)) })}
          />
        </label>
      ))}
    </div>
  );
}

/** Where a connector stands: each window against its cap. */
function Standing({ c }: { c: AdminConnector }) {
  const rows: [string, number, number, number][] = [
    ["This minute", c.minute, c.limits.per_minute, c.caps.per_minute],
    ["This hour", c.hour, c.limits.per_hour, c.caps.per_hour],
    ["Today", c.day, c.limits.per_day, c.caps.per_day],
    ["This month", c.month, c.limits.per_month, c.caps.per_month],
  ];
  return (
    <ul className="ac-standing" aria-label={`${c.label || c.name}'s calls`}>
      {rows.map(([words, used, limit, cap]) => {
        const p = usedPercent(used, cap);
        return (
          <li key={words}>
            <span className="quiet">{words}</span> <span className="ops-mono">{againstWords(used, limit, cap)}</span>
            {p !== null && (
              <svg className="ac-bar" viewBox="0 0 100 6" preserveAspectRatio="none" role="img" aria-label={`${p}% of the cap`}>
                <rect className="ops-bar-track" x="0" y="0" width="100" height="6" rx="3" />
                <rect className={p >= 100 ? "ops-bar-fill is-bad" : "ops-bar-fill is-ok"} x="0" y="0" width={p} height="6" rx="3" />
              </svg>
            )}
          </li>
        );
      })}
    </ul>
  );
}

function ConnectorRow({ c, onChanged, onRemoved, onSignedOut }: { c: AdminConnector; onChanged: (c: AdminConnector) => void; onRemoved: () => void; onSignedOut: () => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [token, setToken] = useState<string | null>(null);
  const [limits, setLimits] = useState<Limits | null>(null);
  const now = Date.now();

  async function run(f: () => Promise<void>, fallback: string) {
    setBusy(true);
    setError("");
    try {
      await f();
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(said(e, fallback));
    } finally {
      setBusy(false);
    }
  }

  async function storeToken(e: FormEvent) {
    e.preventDefault();
    const value = token ?? "";
    setToken(null); // the token leaves the page whether or not it was stored
    await run(async () => onChanged(await changeAdminConnector(c.name, { token: value })), "The token could not be stored.");
  }

  const back = backWords(c.state, c.back, now);
  const command = c.transport === "stdio";
  // P7-11: a connector built into Keystone, weather, takes no token and is
  // switched off, never removed.
  const builtin = c.transport === "builtin";
  return (
    <div className="set-item">
      <div className="set-item-main">
        <p className="sc-name">
          <strong>{c.label || c.name}</strong> <span className="ops-tag">{c.for === "everyone" ? "for everyone" : `for ${c.for_name || c.for}`}</span> <StatePill state={c.state} enabled={c.enabled} />
        </p>
        <p className="set-hint">
          {c.name} · {builtin ? "built into Keystone, needing no key" : command ? `a program on this machine, added from the command line: ${c.command}` : c.url}
          {c.local && " (on this machine or the home network)"}
          {!builtin && ` · ${c.has_token ? "token stored" : "no token"}`} · {c.tools.length} tools
          {c.enabled && back && ` · ${back}`}
        </p>
        {c.why && c.state !== "ready" && <p className="set-hint">Why: {c.why}.</p>}
        {c.problem && <p className="form-error">Could not be reached: {c.problem}</p>}
        <Standing c={c} />
        {c.use.length > 0 && (
          <p className="set-hint">
            This month: {c.use.map((u) => `${u.name || u.person} ${u.calls}`).join(", ")}.
          </p>
        )}
        {token !== null && (
          <form className="set-row" onSubmit={storeToken}>
            <input className="input" type="password" autoComplete="off" aria-label="The new token" placeholder="The new token" value={token} onChange={(e) => setToken(e.target.value)} />
            <button type="submit" className="button button-primary set-small" disabled={busy || token === ""}>
              Store the token
            </button>
            <button type="button" className="button set-small" onClick={() => setToken(null)}>
              Cancel
            </button>
          </form>
        )}
        {limits !== null && (
          <form
            className="set-stack"
            onSubmit={(e) => {
              e.preventDefault();
              void run(async () => {
                onChanged(await changeAdminConnector(c.name, { limits }));
                setLimits(null);
              }, "The limits could not be changed.");
            }}
          >
            <LimitFields value={limits} onChange={setLimits} disabled={busy} />
            <span className="set-row">
              <button type="submit" className="button button-primary set-small" disabled={busy}>
                Save the limits
              </button>
              <button type="button" className="button set-small" onClick={() => setLimits(null)}>
                Cancel
              </button>
            </span>
          </form>
        )}
        {error && (
          <span className="form-error" role="alert">
            {error}
          </span>
        )}
      </div>
      <div className="con-controls">
        <button
          type="button"
          role="switch"
          aria-checked={c.enabled}
          aria-label={`${c.label || c.name}: ${c.enabled ? "on" : "off"}`}
          className={c.enabled ? "set-switch is-on" : "set-switch"}
          disabled={busy}
          onClick={() => void run(async () => onChanged(await changeAdminConnector(c.name, { enabled: !c.enabled })), "The connector could not be switched.")}
        >
          <span className="set-switch-knob" />
          <span className="set-switch-text">{c.enabled ? "On" : "Off"}</span>
        </button>
        <label className="set-check">
          <input type="checkbox" checked={c.outside} disabled={busy} onChange={(e) => void run(async () => onChanged(await changeAdminConnector(c.name, { outside: e.target.checked })), "The connector could not be changed.")} />
          Results are outside content
        </label>
        <span className="set-row">
          <button type="button" className="button set-small" disabled={busy} onClick={() => void run(async () => onChanged(await checkAdminConnector(c.name)), "The connector could not be checked.")}>
            <Icon name="retry" size={16} />
            Check now
          </button>
          <button type="button" className="button set-small" disabled={busy} onClick={() => setLimits(limits === null ? { ...c.limits } : null)}>
            Limits
          </button>
          {!builtin && (
            <button type="button" className="button set-small" disabled={busy} onClick={() => setToken(token === null ? "" : null)}>
              {c.has_token ? "Replace the token" : "Store a token"}
            </button>
          )}
          {!builtin && (
            <button
              type="button"
              className="button set-small"
              disabled={busy}
              onClick={() => {
                const who = c.for === "everyone" ? "everyone" : c.for_name || "the person it is for";
                if (!window.confirm(`Remove ${c.label || c.name}? It goes from ${who}'s chats at once, with its token and its counts.`)) return;
                void run(async () => {
                  await removeAdminConnector(c.name);
                  onRemoved();
                }, "The connector could not be removed.");
              }}
            >
              Remove
            </button>
          )}
        </span>
      </div>
    </div>
  );
}

function AddForm({ forWhom, forName, onAdded, onSignedOut }: { forWhom: string; forName?: string; onAdded: (c: AdminConnector) => void; onSignedOut: () => void }) {
  const [name, setName] = useState("");
  const [label, setLabel] = useState("");
  const [url, setUrl] = useState("");
  const [local, setLocal] = useState(false);
  const [token, setToken] = useState("");
  const [limits, setLimits] = useState<Limits>(noLimits);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function add(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    const value = token;
    setToken(""); // the token leaves the page whether or not it was stored
    try {
      onAdded(await addAdminConnector({ name: name.trim(), label: label.trim(), url: url.trim(), local, for: forWhom, limits, enabled: true, outside: true, token: value || undefined }));
      setName("");
      setLabel("");
      setUrl("");
      setLocal(false);
      setLimits(noLimits);
    } catch (err) {
      if (err instanceof ApiError && err.kind === "signed-out") onSignedOut();
      else setError(said(err, "The connector could not be added."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="set-card set-stack" onSubmit={add} aria-label="Add a connector">
      <h3 className="set-subheading">Add a remote connector{forName ? ` for ${forName}` : " for everyone"}</h3>
      <div className="ac-fields">
        <label className="field">
          <span className="field-label">Name</span>
          <input className="input" value={name} onChange={(e) => setName(e.target.value)} placeholder="notes" />
        </label>
        <label className="field">
          <span className="field-label">Label</span>
          <input className="input" value={label} onChange={(e) => setLabel(e.target.value)} placeholder="Shared notes" />
        </label>
        <label className="field ac-wide">
          <span className="field-label">Address</span>
          <input className="input" value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://mcp.example/mcp" />
        </label>
        <label className="field ac-wide">
          <span className="field-label">Token, if it takes one</span>
          <input className="input" type="password" autoComplete="off" value={token} onChange={(e) => setToken(e.target.value)} />
        </label>
      </div>
      <label className="set-check">
        <input type="checkbox" checked={local} onChange={(e) => setLocal(e.target.checked)} />
        This server is on this machine or the home network
      </label>
      <p className="set-hint">Limits are counted for everyone here together. Leave one empty for none.</p>
      <LimitFields value={limits} onChange={setLimits} disabled={busy} />
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      <div>
        <button type="submit" className="button button-primary" disabled={busy || !name.trim() || !url.trim()}>
          {busy ? "Adding" : "Add and reach it"}
        </button>
      </div>
    </form>
  );
}

function useConnectors(onSignedOut: () => void) {
  const [list, setList] = useState<AdminConnector[] | null>(null);
  const [error, setError] = useState("");
  const load = useCallback(async () => {
    setError("");
    try {
      setList(await listAdminConnectors());
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(said(e, "The admin's connectors could not be read."));
    }
  }, [onSignedOut]);
  useEffect(() => {
    void load();
  }, [load]);
  const put = (c: AdminConnector) => setList((l) => (l ? (l.some((x) => x.name === c.name) ? l.map((x) => (x.name === c.name ? c : x)) : [...l, c].sort((a, b) => a.name.localeCompare(b.name))) : [c]));
  const drop = (name: string) => setList((l) => (l ? l.filter((x) => x.name !== name) : l));
  return { list, error, load, put, drop };
}

function CommandLine() {
  return (
    <section className="set-section">
      <div className="set-section-head">
        <h2 className="set-heading">A program on this machine</h2>
        <Brief
          title="A program on this machine"
          short="Added from the command line only, never from the browser."
          more={[
            "Such a program can read everything Keystone can.",
            "Its token is read from standard input.",
            "The entry names the program and who it is for: everyone, or one person by id.",
            "Once added it is listed here, where it can be switched, limited and removed.",
          ]}
        />
      </div>
      <div className="set-card set-stack">
        <code className="con-command">{"go run ./tools/admin connector add files.json\ngo run ./tools/admin connector token files\ngo run ./tools/admin connector check files"}</code>
      </div>
    </section>
  );
}

/** Providers → Connectors → General, and the connectors for one person, listed with links. */
function General({ onSignedOut }: { onSignedOut: () => void }) {
  const { list, error, load, put, drop } = useConnectors(onSignedOut);
  const general = (list ?? []).filter((c) => c.for === "everyone");
  const forOne = (list ?? []).filter((c) => c.for !== "everyone");
  return (
    <>
      <section className="set-section">
        <div className="set-section-head">
          <h2 className="set-heading">General connectors</h2>
          <Brief
            title="General connectors"
            short="Connectors every person gets, after their own."
            more={[
              "A person sees each by name and state, and can switch it off in a chat.",
              "Switch one off for one person on their Connectors page.",
            ]}
          />
        </div>
        <div className="set-row">
          <button type="button" className="button set-small" onClick={() => void load()}>
            <Icon name="retry" size={16} />
            Read again
          </button>
        </div>
        {error && (
          <p className="form-error" role="alert">
            {error}
          </p>
        )}
        {list === null && !error && <p className="quiet">Loading.</p>}
        {list !== null && (
          <div className="set-card">
            {general.length === 0 && <p className="quiet set-empty">No general connectors yet.</p>}
            {general.map((c) => (
              <ConnectorRow key={c.name} c={c} onChanged={put} onRemoved={() => drop(c.name)} onSignedOut={onSignedOut} />
            ))}
          </div>
        )}
        <AddForm forWhom="everyone" onAdded={put} onSignedOut={onSignedOut} />
      </section>
      {forOne.length > 0 && (
        <section className="set-section">
          <div className="set-section-head">
            <h2 className="set-heading">For one person</h2>
            <p className="set-note">Connectors the admin gave one person alone. Each is changed on that person's Connectors page.</p>
          </div>
          <div className="set-card">
            {forOne.map((c) => (
              <div className="set-item" key={c.name}>
                <p className="sc-name">
                  <strong>{c.label || c.name}</strong> <span className="ops-tag">for {c.for_name || c.for}</span> <StatePill state={c.state} enabled={c.enabled} />{" "}
                  <a href={`/admin/people/${encodeURIComponent(c.for)}/connectors`}>Open</a>
                </p>
              </div>
            ))}
          </div>
        </section>
      )}
      <CommandLine />
    </>
  );
}

/** A person → Connectors: theirs alone, and the general ones switched off for them. */
function ForPerson({ id, onSignedOut }: { id: string; onSignedOut: () => void }) {
  const { list, error, put, drop } = useConnectors(onSignedOut);
  const [off, setOff] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [offError, setOffError] = useState("");
  useEffect(() => {
    listPersonSettings(id).then(
      (all) => setOff(all.find((s) => s.key === generalOffKey)?.value ?? ""),
      (e) => {
        if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
        else setOffError(said(e, "Their settings could not be read."));
      },
    );
  }, [id, onSignedOut]);
  const mine = (list ?? []).filter((c) => c.for === id);
  const general = (list ?? []).filter((c) => c.for === "everyone");
  const name = mine[0]?.for_name || "this person";

  async function toggle(connector: string, switchOff: boolean) {
    if (off === null) return;
    setBusy(true);
    setOffError("");
    try {
      const done = await changePersonSetting(id, generalOffKey, withSwitch(off, connector, switchOff) || null);
      setOff(done.setting.value);
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setOffError(said(e, "The change could not be saved."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <p className="set-hint">
        <a href="/admin/connectors">All connectors</a> · <a href={`/admin/people/${encodeURIComponent(id)}/settings`}>Their settings</a>
      </p>
      <section className="set-section">
        <div className="set-section-head">
          <h2 className="set-heading">Connectors for {name}</h2>
          <p className="set-note">Connectors only this person gets, after their own and before the general ones. Each change is written in their own log, so they can see it.</p>
        </div>
        {error && (
          <p className="form-error" role="alert">
            {error}
          </p>
        )}
        {list === null && !error && <p className="quiet">Loading.</p>}
        {list !== null && (
          <div className="set-card">
            {mine.length === 0 && <p className="quiet set-empty">None for this person yet.</p>}
            {mine.map((c) => (
              <ConnectorRow key={c.name} c={c} onChanged={put} onRemoved={() => drop(c.name)} onSignedOut={onSignedOut} />
            ))}
          </div>
        )}
        <AddForm forWhom={id} forName={mine[0]?.for_name} onAdded={put} onSignedOut={onSignedOut} />
      </section>
      <section className="set-section">
        <div className="set-section-head">
          <h2 className="set-heading">General connectors for {name}</h2>
          <p className="set-note">A general connector switched off here is never offered in their chats, and they do not see it.</p>
        </div>
        {offError && (
          <p className="form-error" role="alert">
            {offError}
          </p>
        )}
        <div className="set-card">
          {general.length === 0 && <p className="quiet set-empty">No general connectors.</p>}
          {general.map((c) => {
            const isOff = namesOf(off ?? "").includes(c.name);
            return (
              <div className="set-item" key={c.name}>
                <p className="sc-name">
                  <strong>{c.label || c.name}</strong> <StatePill state={c.state} enabled={c.enabled} />
                </p>
                <button
                  type="button"
                  role="switch"
                  aria-checked={!isOff}
                  aria-label={`${c.label || c.name} for ${name}: ${isOff ? "off" : "on"}`}
                  className={!isOff ? "set-switch is-on" : "set-switch"}
                  disabled={busy || off === null}
                  onClick={() => void toggle(c.name, !isOff)}
                >
                  <span className="set-switch-knob" />
                  <span className="set-switch-text">{isOff ? "Off" : "On"}</span>
                </button>
              </div>
            );
          })}
        </div>
      </section>
    </>
  );
}

/** /admin/connectors and /admin/people/{id}/connectors. */
export function AdminConnectorsPage({ path, onSignedOut }: { path: string; onSignedOut: () => void }) {
  const m = personPath.exec(path);
  return <Frame>{m ? <ForPerson id={m[1]} onSignedOut={onSignedOut} /> : <General onSignedOut={onSignedOut} />}</Frame>;
}

/** The Operations rows on the Install tab: each admin connector's state, calls today and this month against its limits, and use for each person. */
export function AdminConnectorsWatch() {
  const [list, setList] = useState<AdminConnector[] | null>(null);
  useEffect(() => {
    listAdminConnectors().then(setList, () => setList([]));
  }, []);
  if (!list || list.length === 0) return null;
  const now = Date.now();
  return (
    <>
      <h3 className="ops-over">Connectors</h3>
      <div className="ops-table-wrap">
        <table className="ops-table">
          <thead>
            <tr>
              <th>Connector</th>
              <th>For</th>
              <th>State</th>
              <th>Today</th>
              <th>This month</th>
              <th>Each person this month</th>
            </tr>
          </thead>
          <tbody>
            {list.map((c) => (
              <tr key={c.name}>
                <td className="ops-name">
                  <a href={c.for === "everyone" ? "/admin/connectors" : `/admin/people/${encodeURIComponent(c.for)}/connectors`}>{c.label || c.name}</a>
                </td>
                <td>{c.for === "everyone" ? "Everyone" : c.for_name || c.for}</td>
                <td>
                  <StatePill state={c.state} enabled={c.enabled} /> <span className="ops-small">{c.enabled ? backWords(c.state, c.back, now) : ""}</span>
                </td>
                <td className="ops-mono">{againstWords(c.day, c.limits.per_day, c.caps.per_day)}</td>
                <td className="ops-mono">{againstWords(c.month, c.limits.per_month, c.caps.per_month)}</td>
                <td className="ops-small">{c.use.length ? c.use.map((u) => `${u.name || u.person} ${u.calls}`).join(", ") : "None yet"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}
