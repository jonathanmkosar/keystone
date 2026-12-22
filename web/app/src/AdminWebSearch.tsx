// The admin's web search providers (P7-08): Providers → Web search →
// General at /admin/web-search, A person → Web search at
// /admin/people/{id}/web-search, and the Operations rows on the Install
// tab. Add a provider for everyone or for one person, its key written and
// never shown, its order, quota and switch; the strategy (web.strategy);
// the general providers switched off for one person (their
// web.general_off); and providers kept for a person who is gone, with only
// a remove button. Drawn from the settings screens and Operations with the
// tokens (design/README.md); provisional on the settings mockups (P1-07).
// docs/architecture/web-search.md, "The screens".

import { useCallback, useEffect, useState, type ReactNode } from "react";
import { ApiError } from "./api";
import { changeInstallSetting, changePersonSetting, listInstallSettings, listPersonSettings, type AdminSetting } from "./adminSettingsCalls";
import { Icon } from "./Icon";
import { Brief } from "./Info"; // a short line, the rest behind an i (decision 1089)
import { Mark } from "./Mark";
import {
  addAdminSearch,
  changeAdminSearch,
  listAdminSearch,
  orderAdminSearch,
  readSearchUse,
  removeAdminSearch,
  type AdminList,
  type AdminProvider,
  type PersonUse,
  type SearchKind,
} from "./searchCalls";
import { namesOf, withSwitch } from "./sharedConnectorWords";
import { dollarsOf, leftWords, moved, needsAttention, nextWords } from "./searchWords";
import { draftOf, EntryFields, entryOf, SearchPill, type EntryDraft } from "./WebSearchSettings";
import "./admin-settings.css";
import "./admin-connectors.css";
import "./operations.css";
import "./web-search.css";

const personPath = /^\/admin\/people\/([a-f0-9]{16})\/web-search\/?$/;
const generalOffKey = "web.general_off";
const strategyKey = "web.strategy";

/** Whether a page path is one of the admin's web search screens. */
export function isAdminSearchPath(path: string): boolean {
  return path === "/admin/web-search" || personPath.test(path);
}

/** Where one of the admin's providers is changed. */
export function settingsPathOf(p: { for: string; gone?: boolean }): string {
  return p.for === "everyone" || p.gone ? "/admin/web-search" : `/admin/people/${encodeURIComponent(p.for)}/web-search`;
}

function said(e: unknown, fallback: string): string {
  if (e instanceof ApiError && e.said) return e.said;
  return fallback;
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
          <a className="set-tab" href="/admin/connectors">
            Connectors
          </a>
          <a className="set-tab active" aria-current="page" href="/admin/web-search">
            Web search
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

function forWords(p: AdminProvider): string {
  if (p.for === "everyone") return "for everyone";
  if (p.gone) return "for a person who is gone";
  return `for ${p.for_name || p.for}`;
}

function ProviderRow({
  p,
  kinds,
  first,
  last,
  onChanged,
  onRemoved,
  onMove,
  onSignedOut,
}: {
  p: AdminProvider;
  kinds: SearchKind[];
  first: boolean;
  last: boolean;
  onChanged: (p: AdminProvider) => void;
  onRemoved: () => void;
  onMove: (by: -1 | 1) => void;
  onSignedOut: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [key, setKey] = useState<string | null>(null);
  const [editing, setEditing] = useState<EntryDraft | null>(null);
  const now = Date.now();

  async function run(f: () => Promise<void>, fallback: string): Promise<boolean> {
    setBusy(true);
    setError("");
    try {
      await f();
      return true;
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(said(e, fallback));
      return false;
    } finally {
      setBusy(false);
    }
  }

  const remove = (
    <button
      type="button"
      className="button set-small"
      disabled={busy}
      onClick={() => {
        const who = p.for === "everyone" ? "everyone" : p.gone ? "the person who is gone" : p.for_name || "the person it is for";
        if (!window.confirm(`Remove ${p.name}? It goes from ${who}'s searches at once, and its key is deleted from the install vault. Its counts stay as a record.`)) return;
        void run(async () => {
          await removeAdminSearch(p.name);
          onRemoved();
        }, "The provider could not be removed.");
      }}
    >
      <Icon name="trash" size={16} />
      Remove
    </button>
  );

  const next = nextWords(p.state, p.until, p.test_due, now);
  const facts = [
    p.kind_title,
    p.endpoint || "the usual address",
    p.trusted ? "trusted off the home network" : "",
    p.takes_key ? (p.key_set ? "key stored" : "no key yet") : "takes no key",
    `left: ${leftWords(p.left, p.left_from, p.monthly_quota)}`,
    p.free_quota ? `${p.free_quota} free a month` : "",
    p.cost_per_search ? `$${p.cost_per_search} a search` : "",
    `${p.searches} search${p.searches === 1 ? "" : "es"} this month, ${dollarsOf(p.cost_micros)}`,
  ].filter(Boolean);
  return (
    <div className="set-item">
      <div className="set-item-main">
        <p className="sc-name">
          <strong>{p.name}</strong> <span className="ops-tag">{forWords(p)}</span> <SearchPill state={p.state} enabled={p.enabled} />
          {p.enabled && next && <span className="ops-small">{next}</span>}
        </p>
        <p className="set-hint ws-meta">{facts.join(" · ")}</p>
        {p.gone && <p className="set-hint">The person it was kept for is no longer on this Keystone. Nobody searches it; its key stays in the install vault until you remove it.</p>}
        {p.enabled && p.why && p.state !== "ready" && <p className="set-hint">Why: {p.why}.</p>}
        {p.use.length > 0 && <p className="set-hint">This month: {p.use.map((u) => `${u.name || "a person who is gone"} ${u.searches}`).join(", ")}.</p>}
        {key !== null && (
          <form
            className="set-row"
            onSubmit={(e) => {
              e.preventDefault();
              const value = key;
              setKey(null); // the key leaves the page whether or not it was stored
              void run(async () => onChanged(await changeAdminSearch(p.name, { key: value })), "The key could not be stored.");
            }}
          >
            <input className="input" type="password" autoComplete="off" aria-label={`A new key for ${p.name}`} placeholder="The new key" value={key} onChange={(e) => setKey(e.target.value)} />
            <button type="submit" className="button button-primary set-small" disabled={busy || key === ""}>
              Store the key
            </button>
            <button type="button" className="button set-small" onClick={() => setKey(null)}>
              Cancel
            </button>
          </form>
        )}
        {editing !== null && (
          <form
            className="set-stack"
            onSubmit={(e) => {
              e.preventDefault();
              const { endpoint, monthly_quota, free_quota, resets, cost_per_search } = entryOf(editing);
              void run(async () => {
                onChanged(await changeAdminSearch(p.name, { endpoint, monthly_quota, free_quota, resets, cost_per_search }));
                setEditing(null);
              }, "The provider could not be changed.");
            }}
          >
            <EntryFields kinds={kinds} value={editing} onChange={setEditing} isNew={false} disabled={busy} />
            <span className="set-row">
              <button type="submit" className="button button-primary set-small" disabled={busy}>
                Save
              </button>
              <button type="button" className="button set-small" onClick={() => setEditing(null)}>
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
        {p.gone ? (
          <span className="set-row">{remove}</span>
        ) : (
          <>
            <button
              type="button"
              role="switch"
              aria-checked={p.enabled}
              aria-label={`${p.name}: ${p.enabled ? "on" : "off"}`}
              className={p.enabled ? "set-switch is-on" : "set-switch"}
              disabled={busy}
              onClick={() => void run(async () => onChanged(await changeAdminSearch(p.name, { enabled: !p.enabled })), "The provider could not be switched.")}
            >
              <span className="set-switch-knob" />
              <span className="set-switch-text">{p.enabled ? "On" : "Off"}</span>
            </button>
            {p.kind === "searxng" && (
              <label className="set-check">
                <input type="checkbox" checked={p.trusted} disabled={busy} onChange={(e) => void run(async () => onChanged(await changeAdminSearch(p.name, { trusted: e.target.checked })), "The provider could not be changed.")} />
                Trusted off the home network
              </label>
            )}
            <span className="set-row">
              <button type="button" className="button set-small" disabled={busy || first} aria-label={`Move ${p.name} up`} onClick={() => onMove(-1)}>
                Up
              </button>
              <button type="button" className="button set-small" disabled={busy || last} aria-label={`Move ${p.name} down`} onClick={() => onMove(1)}>
                Down
              </button>
              <button type="button" className="button set-small" disabled={busy} onClick={() => setEditing(editing === null ? draftOf(p) : null)}>
                <Icon name="pencil" size={16} />
                Edit
              </button>
              {p.takes_key && (
                <button type="button" className="button set-small" disabled={busy} onClick={() => setKey(key === null ? "" : null)}>
                  {p.key_set ? "Replace the key" : "Store a key"}
                </button>
              )}
              {remove}
            </span>
          </>
        )}
      </div>
    </div>
  );
}

function AddForm({ kinds, forWhom, forName, onAdded, onSignedOut }: { kinds: SearchKind[]; forWhom: string; forName?: string; onAdded: (p: AdminProvider) => void; onSignedOut: () => void }) {
  const [draft, setDraft] = useState<EntryDraft>(() => draftOf(undefined, kinds[0]?.name ?? ""));
  const [trusted, setTrusted] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    if (!draft.kind && kinds[0]) setDraft((d) => ({ ...d, kind: kinds[0].name }));
  }, [kinds, draft.kind]);

  async function add(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    const key = draft.key;
    setDraft((d) => ({ ...d, key: "" })); // the key leaves the page whether or not it was stored
    try {
      onAdded(await addAdminSearch({ ...entryOf(draft), enabled: true, trusted: draft.kind === "searxng" && trusted, for: forWhom }, key));
      setDraft(draftOf(undefined, draft.kind));
      setTrusted(false);
    } catch (err) {
      if (err instanceof ApiError && err.kind === "signed-out") onSignedOut();
      else setError(said(err, "The provider could not be added."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="set-card set-stack" onSubmit={add} aria-label="Add a provider">
      <h3 className="set-subheading">Add a provider {forWhom === "everyone" ? "for everyone" : `for ${forName || "this person"}`}</h3>
      <EntryFields kinds={kinds} value={draft} onChange={setDraft} isNew disabled={busy} />
      {draft.kind === "searxng" && (
        <label className="set-check">
          <input type="checkbox" checked={trusted} onChange={(e) => setTrusted(e.target.checked)} />
          Trust this address though it is not on this machine or the home network
        </label>
      )}
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      <div>
        <button type="submit" className="button button-primary" disabled={busy || !draft.name.trim() || !draft.kind}>
          {busy ? "Adding" : "Add it"}
        </button>
      </div>
    </form>
  );
}

function useList(onSignedOut: () => void) {
  const [list, setList] = useState<AdminList | null>(null);
  const [error, setError] = useState("");
  const load = useCallback(async () => {
    setError("");
    try {
      setList(await listAdminSearch());
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(said(e, "The admin's search providers could not be read."));
    }
  }, [onSignedOut]);
  useEffect(() => {
    void load();
  }, [load]);
  const put = (p: AdminProvider) =>
    setList((l) => (l ? { ...l, providers: l.providers.some((x) => x.name === p.name) ? l.providers.map((x) => (x.name === p.name ? p : x)) : [...l.providers, p] } : l));
  const drop = (name: string) => setList((l) => (l ? { ...l, providers: l.providers.filter((x) => x.name !== name) } : l));
  return { list, setList, error, load, put, drop };
}

/** A group of providers in their order, each movable within the group. */
function Group({
  rows,
  kinds,
  empty,
  setList,
  put,
  drop,
  onSignedOut,
}: {
  rows: AdminProvider[];
  kinds: SearchKind[];
  empty: string;
  setList: (l: AdminList) => void;
  put: (p: AdminProvider) => void;
  drop: (name: string) => void;
  onSignedOut: () => void;
}) {
  const [error, setError] = useState("");
  const names = rows.map((r) => r.name);
  async function move(name: string, by: -1 | 1) {
    const order = moved(names, name, by);
    if (order === names) return;
    setError("");
    try {
      setList(await orderAdminSearch(order));
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(said(e, "The order could not be saved."));
    }
  }
  return (
    <div className="set-card">
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      {rows.length === 0 && <p className="quiet set-empty">{empty}</p>}
      {rows.map((p, i) => (
        <ProviderRow
          key={p.name}
          p={p}
          kinds={kinds}
          first={i === 0}
          last={i === rows.length - 1}
          onChanged={put}
          onRemoved={() => drop(p.name)}
          onMove={(by) => void move(p.name, by)}
          onSignedOut={onSignedOut}
        />
      ))}
    </div>
  );
}

const strategyWords: Record<string, string> = {
  free_first: "Free quota first, then the rest in order",
  order: "In the order set",
  weighted: "Spread by each provider's share of quota left",
};

function Strategy({ onSignedOut }: { onSignedOut: () => void }) {
  const [setting, setSetting] = useState<AdminSetting | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    listInstallSettings().then(
      (all) => setSetting(all.find((s) => s.key === strategyKey) ?? null),
      (e) => {
        if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
        else setError(said(e, "The strategy could not be read."));
      },
    );
  }, [onSignedOut]);
  if (!setting) return error ? <p className="form-error">{error}</p> : null;
  return (
    <div className="set-card set-stack">
      <label className="field">
        <span className="field-label">How a search picks among ready providers</span>
        <select
          className="input"
          value={setting.value}
          disabled={busy}
          onChange={async (e) => {
            setBusy(true);
            setError("");
            try {
              setSetting((await changeInstallSetting(strategyKey, e.target.value)).setting);
            } catch (err) {
              if (err instanceof ApiError && err.kind === "signed-out") onSignedOut();
              else setError(said(err, "The strategy could not be changed."));
            } finally {
              setBusy(false);
            }
          }}
        >
          {setting.options.map((o) => (
            <option key={o} value={o}>
              {strategyWords[o] ?? o}
            </option>
          ))}
        </select>
        <span className="set-hint">
          Within each group: a person's own first, then the admin's for them, then the general ones. {setting.restart ? "Takes effect when Keystone restarts." : ""}
          {setting.pending ? ` Keystone runs with ${strategyWords[setting.in_force ?? ""] ?? setting.in_force} until then.` : ""}
        </span>
      </label>
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
    </div>
  );
}

/** Providers → Web search → General: the general providers, the strategy, and those for one person listed with links. */
function General({ onSignedOut }: { onSignedOut: () => void }) {
  const { list, setList, error, load, put, drop } = useList(onSignedOut);
  const providers = list?.providers ?? [];
  const general = providers.filter((p) => p.for === "everyone");
  const forOne = providers.filter((p) => p.for !== "everyone" && !p.gone);
  const gone = providers.filter((p) => p.gone);
  const kinds = list?.kinds ?? [];
  return (
    <>
      <section className="set-section">
        <div className="set-section-head">
          <h2 className="set-heading">General search providers</h2>
          <Brief
            title="General search providers"
            short="Providers every person gets, after their own."
            more={[
              "Any the admin set for that person come before these.",
              "A person sees each by name and state only, never its key, address or cost.",
              "Switch one off for one person on their Web search page.",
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
        {list !== null && <Group rows={general} kinds={kinds} empty="No general providers yet." setList={setList} put={put} drop={drop} onSignedOut={onSignedOut} />}
        {list !== null && <AddForm kinds={kinds} forWhom="everyone" onAdded={put} onSignedOut={onSignedOut} />}
      </section>
      <section className="set-section">
        <div className="set-section-head">
          <h2 className="set-heading">Strategy</h2>
          <p className="set-note">The install setting web.strategy, for everyone.</p>
        </div>
        <Strategy onSignedOut={onSignedOut} />
      </section>
      {forOne.length > 0 && (
        <section className="set-section">
          <div className="set-section-head">
            <h2 className="set-heading">For one person</h2>
            <p className="set-note">Providers the admin set up for one person alone. Each is changed on that person's Web search page.</p>
          </div>
          <div className="set-card">
            {forOne.map((p) => (
              <div className="set-item" key={p.name}>
                <p className="sc-name">
                  <strong>{p.name}</strong> <span className="ops-tag">{forWords(p)}</span> <SearchPill state={p.state} enabled={p.enabled} /> <a href={settingsPathOf(p)}>Open</a>
                </p>
              </div>
            ))}
          </div>
        </section>
      )}
      {gone.length > 0 && (
        <section className="set-section">
          <div className="set-section-head">
            <h2 className="set-heading">For people who are gone</h2>
            <Brief
              title="For people who are gone"
              short="Providers kept for a person no longer here. Nobody searches them."
              more={[
                "Their keys are never deleted by themselves. Remove each when you no longer need it.",
              ]}
            />
          </div>
          <Group rows={gone} kinds={kinds} empty="" setList={setList} put={put} drop={drop} onSignedOut={onSignedOut} />
        </section>
      )}
    </>
  );
}

/** A person → Web search: theirs alone, and the general ones switched off for them. */
function ForPerson({ id, onSignedOut }: { id: string; onSignedOut: () => void }) {
  const { list, setList, error, put, drop } = useList(onSignedOut);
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
  const providers = list?.providers ?? [];
  const mine = providers.filter((p) => p.for === id);
  const general = providers.filter((p) => p.for === "everyone");
  const name = list?.people?.find((x) => x.id === id)?.name || mine[0]?.for_name || "this person";
  const kinds = list?.kinds ?? [];

  async function toggle(provider: string, switchOff: boolean) {
    if (off === null) return;
    setBusy(true);
    setOffError("");
    try {
      const done = await changePersonSetting(id, generalOffKey, withSwitch(off, provider, switchOff) || null);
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
        <a href="/admin/web-search">All search providers</a> · <a href={`/admin/people/${encodeURIComponent(id)}/settings`}>Their settings</a>
      </p>
      <section className="set-section">
        <div className="set-section-head">
          <h2 className="set-heading">Search providers for {name}</h2>
          <Brief
            title="Search providers for one person"
            short="Providers only this person gets, before the general ones."
            more={[
              "Their own providers are tried first.",
              "Each change is written in their own log, so they can see it.",
              "They see these by name only.",
            ]}
          />
        </div>
        {error && (
          <p className="form-error" role="alert">
            {error}
          </p>
        )}
        {list === null && !error && <p className="quiet">Loading.</p>}
        {list !== null && <Group rows={mine} kinds={kinds} empty="None for this person yet." setList={setList} put={put} drop={drop} onSignedOut={onSignedOut} />}
        {list !== null && <AddForm kinds={kinds} forWhom={id} forName={name} onAdded={put} onSignedOut={onSignedOut} />}
      </section>
      <section className="set-section">
        <div className="set-section-head">
          <h2 className="set-heading">General search providers for {name}</h2>
          <p className="set-note">A general provider switched off here is never sent their searches, and they do not see it.</p>
        </div>
        {offError && (
          <p className="form-error" role="alert">
            {offError}
          </p>
        )}
        <div className="set-card">
          {general.length === 0 && <p className="quiet set-empty">No general providers.</p>}
          {general.map((p) => {
            const isOff = namesOf(off ?? "").includes(p.name);
            return (
              <div className="set-item" key={p.name}>
                <p className="sc-name">
                  <strong>{p.name}</strong> <SearchPill state={p.state} enabled={p.enabled} />
                </p>
                <button
                  type="button"
                  role="switch"
                  aria-checked={!isOff}
                  aria-label={`${p.name} for ${name}: ${isOff ? "off" : "on"}`}
                  className={!isOff ? "set-switch is-on" : "set-switch"}
                  disabled={busy || off === null}
                  onClick={() => void toggle(p.name, !isOff)}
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

/** /admin/web-search and /admin/people/{id}/web-search. */
export function AdminWebSearchPage({ path, onSignedOut }: { path: string; onSignedOut: () => void }) {
  const m = personPath.exec(path);
  return <Frame>{m ? <ForPerson id={m[1]} onSignedOut={onSignedOut} /> : <General onSignedOut={onSignedOut} />}</Frame>;
}

/** The Operations rows on the Install tab: each of the admin's providers, and each person's search use, their own only as counts. */
export function AdminSearchWatch() {
  const [list, setList] = useState<AdminList | null>(null);
  const [use, setUse] = useState<PersonUse[] | null>(null);
  useEffect(() => {
    listAdminSearch().then(setList, () => setList(null));
    readSearchUse().then(setUse, () => setUse(null));
  }, []);
  const now = Date.now();
  const providers = list?.providers ?? [];
  return (
    <>
      {providers.length > 0 && (
        <>
          <h3 className="ops-over">Web search providers</h3>
          <div className="ops-table-wrap">
            <table className="ops-table">
              <thead>
                <tr>
                  <th>Provider</th>
                  <th>For</th>
                  <th>State</th>
                  <th>Quota left</th>
                  <th>This month</th>
                  <th>Each person this month</th>
                </tr>
              </thead>
              <tbody>
                {providers.map((p) => (
                  <tr key={p.name}>
                    <td className="ops-name">
                      <a href={settingsPathOf(p)}>{p.name}</a>
                      {needsAttention(p.state, p.enabled) && <span className="ops-small"> change it</span>}
                    </td>
                    <td>{p.for === "everyone" ? "Everyone" : p.gone ? "A person who is gone" : p.for_name || p.for}</td>
                    <td>
                      <SearchPill state={p.state} enabled={p.enabled} /> <span className="ops-small">{p.enabled ? nextWords(p.state, p.until, p.test_due, now) : ""}</span>
                    </td>
                    <td className="ops-mono">{leftWords(p.left, p.left_from, p.monthly_quota)}</td>
                    <td className="ops-mono">
                      {p.searches}, {dollarsOf(p.cost_micros)}
                    </td>
                    <td className="ops-small">{p.use.length ? p.use.map((u) => `${u.name || "a person who is gone"} ${u.searches}`).join(", ") : "None yet"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
      {use && use.length > 0 && (
        <>
          <h3 className="ops-over">Web search by person</h3>
          <div className="ops-table-wrap">
            <table className="ops-table">
              <thead>
                <tr>
                  <th>Person</th>
                  <th>Their own providers</th>
                  <th>The admin's, by provider</th>
                </tr>
              </thead>
              <tbody>
                {use.map((u) => (
                  <tr key={u.person}>
                    <td className="ops-name">{u.name}</td>
                    <td className="ops-mono">
                      {u.problem
                        ? "Not read"
                        : u.own_providers === 0
                          ? "None"
                          : `${u.own_providers} provider${u.own_providers === 1 ? "" : "s"}: ${u.own.searches} search${u.own.searches === 1 ? "" : "es"}, ${dollarsOf(u.own.cost_micros)}`}
                    </td>
                    <td className="ops-small">{u.admin.length ? u.admin.map((a) => `${a.provider} ${a.searches}`).join(", ") : "None yet"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p className="ops-small">A person's own providers are shown only as counts, never by name or key. Opening this tab writes the read in each person's log.</p>
        </>
      )}
    </>
  );
}
