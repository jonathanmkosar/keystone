// A person's web search providers (P7-08): Settings → Web search, their own
// providers (add, order, key, quota, switch, remove) and, below them, the
// admin's they get by name only; and Operations' Web search rows, the state,
// quota left, next reset or test and searches this month of every provider
// they use. Drawn from the settings screens and Operations with the tokens
// (design/README.md); provisional on the settings mockups (P1-07).
// docs/architecture/web-search.md, "The screens".

import { useEffect, useState, type FormEvent } from "react";
import { Link } from "react-router";
import { ApiError } from "./api";
import { Icon } from "./Icon";
import { addOwn, changeOwn, orderOwn, readSearch, removeOwn, type Entry, type Offer, type OwnProvider, type SearchKind, type SearchView } from "./searchCalls";
import { dollarsOf, leftWords, moved, needsAttention, nextWords, searchStateWords, wholeOf } from "./searchWords";
import { said, Section, useLoaded, Waiting } from "./SettingsParts";
import "./admin-connectors.css";
import "./web-search.css";

export function SearchPill({ state, enabled = true }: { state: string; enabled?: boolean }) {
  const w = searchStateWords(state, enabled);
  return <span className={`ops-pill${w.tone === "idle" ? "" : ` is-${w.tone}`}`}>{w.text}</span>;
}

/** The fields of an entry a person or the admin sets, shared by both screens. */
export function EntryFields({
  kinds,
  value,
  onChange,
  isNew,
  disabled,
}: {
  kinds: SearchKind[];
  value: EntryDraft;
  onChange: (d: EntryDraft) => void;
  isNew: boolean;
  disabled?: boolean;
}) {
  const kind = kinds.find((k) => k.name === value.kind);
  const set = (part: Partial<EntryDraft>) => onChange({ ...value, ...part });
  return (
    <div className="ac-fields">
      {isNew && (
        <>
          <label className="field">
            <span className="field-label">Name</span>
            <input className="input set-mono" value={value.name} disabled={disabled} autoComplete="off" spellCheck={false} placeholder="search-one" onChange={(e) => set({ name: e.target.value })} />
          </label>
          <label className="field">
            <span className="field-label">Kind</span>
            <select className="input" value={value.kind} disabled={disabled} onChange={(e) => set({ kind: e.target.value })}>
              {kinds.map((k) => (
                <option key={k.name} value={k.name}>
                  {k.title}
                </option>
              ))}
            </select>
          </label>
        </>
      )}
      <label className="field ac-wide">
        <span className="field-label">{kind?.needs_endpoint ? "Address" : "Address, if not the usual one"}</span>
        <input
          className="input set-mono"
          value={value.endpoint}
          disabled={disabled}
          autoComplete="off"
          spellCheck={false}
          placeholder={kind?.needs_endpoint ? "http://192.168.1.20:8080" : "Leave empty for the usual address"}
          onChange={(e) => set({ endpoint: e.target.value })}
        />
      </label>
      {isNew && kind?.takes_key && (
        <label className="field ac-wide">
          <span className="field-label">Key</span>
          <input className="input" type="password" value={value.key} disabled={disabled} autoComplete="off" spellCheck={false} onChange={(e) => set({ key: e.target.value })} />
          <span className="set-hint">Sent once and kept encrypted. Keystone never shows it again.</span>
        </label>
      )}
      <label className="field">
        <span className="field-label">Searches a month</span>
        <input className="input" type="number" min={0} inputMode="numeric" value={value.monthly} disabled={disabled} placeholder="Not known" onChange={(e) => set({ monthly: e.target.value })} />
      </label>
      <label className="field">
        <span className="field-label">Of those, free</span>
        <input className="input" type="number" min={0} inputMode="numeric" value={value.free} disabled={disabled} placeholder="None" onChange={(e) => set({ free: e.target.value })} />
      </label>
      <label className="field">
        <span className="field-label">Quota starts again</span>
        <input className="input" value={value.resets} disabled={disabled} placeholder="Day 1 to 31, or rolling" onChange={(e) => set({ resets: e.target.value })} />
      </label>
      <label className="field">
        <span className="field-label">Dollars a search past the free ones</span>
        <input className="input" type="number" min={0} step="any" value={value.cost} disabled={disabled} placeholder="0" onChange={(e) => set({ cost: e.target.value })} />
      </label>
    </div>
  );
}

/** A provider's fields as typed. */
export type EntryDraft = { name: string; kind: string; endpoint: string; key: string; monthly: string; free: string; resets: string; cost: string };

export function draftOf(p?: { name: string; kind: string; endpoint?: string; monthly_quota: number; free_quota: number; resets?: string; cost_per_search: number }, kind = ""): EntryDraft {
  if (!p) return { name: "", kind, endpoint: "", key: "", monthly: "", free: "", resets: "", cost: "" };
  return {
    name: p.name,
    kind: p.kind,
    endpoint: p.endpoint ?? "",
    key: "",
    monthly: p.monthly_quota ? String(p.monthly_quota) : "",
    free: p.free_quota ? String(p.free_quota) : "",
    resets: p.resets ?? "",
    cost: p.cost_per_search ? String(p.cost_per_search) : "",
  };
}

/** The fields of a draft as an entry's, the name and kind with them. */
export function entryOf(d: EntryDraft): Entry {
  return {
    name: d.name.trim(),
    kind: d.kind,
    endpoint: d.endpoint.trim(),
    monthly_quota: wholeOf(d.monthly),
    free_quota: wholeOf(d.free),
    resets: d.resets.trim().toLowerCase(),
    cost_per_search: Math.max(0, Number(d.cost) || 0),
  };
}

function OwnRow({
  p,
  first,
  last,
  kinds,
  busy,
  onAct,
  onMove,
}: {
  p: OwnProvider;
  first: boolean;
  last: boolean;
  kinds: SearchKind[];
  busy: boolean;
  onAct: (f: () => Promise<unknown>, fallback: string, onError?: (words: string) => void) => Promise<boolean>;
  onMove: (by: -1 | 1) => void;
}) {
  const [editing, setEditing] = useState<EntryDraft | null>(null);
  const [key, setKey] = useState<string | null>(null);
  const [error, setError] = useState("");
  // Each change shows its refusal on the row it was made on.
  const run = (f: () => Promise<unknown>, fallback: string) => {
    setError("");
    return onAct(f, fallback, setError);
  };
  const next = nextWords(p.state, p.until, p.test_due, Date.now());
  const facts = [
    p.kind_title,
    p.endpoint || "the usual address",
    p.takes_key ? (p.key_set ? "key stored" : "no key yet") : "takes no key",
    `left: ${leftWords(p.left, p.left_from, p.monthly_quota)}`,
    `${p.searches} search${p.searches === 1 ? "" : "es"} this month${p.cost_micros ? `, ${dollarsOf(p.cost_micros)}` : ""}`,
  ];
  return (
    <div className="set-item">
      <div className="set-item-main">
        <p className="sc-name">
          <strong>{p.name}</strong> <SearchPill state={p.state} enabled={p.enabled} />
          {p.enabled && next && <span className="ops-small">{next}</span>}
        </p>
        <p className="set-hint ws-meta">{facts.join(" · ")}</p>
        {p.enabled && p.why && p.state !== "ready" && <p className="set-hint">Why: {p.why}.</p>}
        {error && (
          <span className="form-error" role="alert">
            {error}
          </span>
        )}
        {key !== null && (
          <form
            className="set-row"
            onSubmit={(e) => {
              e.preventDefault();
              const value = key;
              setKey(null); // the key leaves the page whether or not it was stored
              void run(() => changeOwn(p.name, { key: value }), "The key could not be stored.");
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
            onSubmit={async (e: FormEvent) => {
              e.preventDefault();
              const { endpoint, monthly_quota, free_quota, resets, cost_per_search } = entryOf(editing);
              if (await run(() => changeOwn(p.name, { endpoint, monthly_quota, free_quota, resets, cost_per_search }), "The provider could not be changed.")) setEditing(null);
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
      </div>
      <div className="con-controls">
        <button
          type="button"
          role="switch"
          aria-checked={p.enabled}
          aria-label={`${p.name}: ${p.enabled ? "on" : "off"}`}
          className={p.enabled ? "set-switch is-on" : "set-switch"}
          disabled={busy}
          onClick={() => void run(() => changeOwn(p.name, { enabled: !p.enabled }), "The provider could not be switched.")}
        >
          <span className="set-switch-knob" />
          <span className="set-switch-text">{p.enabled ? "On" : "Off"}</span>
        </button>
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
          <button
            type="button"
            className="button set-small"
            disabled={busy}
            onClick={() => {
              if (!window.confirm(`Remove ${p.name}? Its key is deleted from your vault. Its counts stay as a record.`)) return;
              void run(() => removeOwn(p.name), "The provider could not be removed.");
            }}
          >
            <Icon name="trash" size={16} />
            Remove
          </button>
        </span>
      </div>
    </div>
  );
}

function AddOwn({ kinds, onAdded, onSignedOut }: { kinds: SearchKind[]; onAdded: () => void; onSignedOut: () => void }) {
  const [draft, setDraft] = useState<EntryDraft>(() => draftOf(undefined, kinds[0]?.name ?? ""));
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  if (!open) {
    return (
      <div>
        <button type="button" className="button" onClick={() => setOpen(true)}>
          <Icon name="plus" size={16} />
          Add a provider
        </button>
      </div>
    );
  }
  return (
    <form
      className="set-card set-stack"
      aria-label="Add a provider"
      onSubmit={async (e) => {
        e.preventDefault();
        setBusy(true);
        setError("");
        const key = draft.key;
        // The key leaves the page whether or not it was stored.
        setDraft({ ...draft, key: "" });
        try {
          await addOwn({ ...entryOf(draft), enabled: true }, key);
          setDraft(draftOf(undefined, draft.kind));
          setOpen(false);
          onAdded();
        } catch (err) {
          if (err instanceof ApiError && err.kind === "signed-out") onSignedOut();
          else setError(said(err, "The provider could not be added."));
        } finally {
          setBusy(false);
        }
      }}
    >
      <h3 className="set-subheading">Add a provider</h3>
      <EntryFields kinds={kinds} value={draft} onChange={setDraft} isNew disabled={busy} />
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      <div className="set-row">
        <button type="submit" className="button button-primary" disabled={busy || !draft.name.trim() || !draft.kind}>
          Add it
        </button>
        <button type="button" className="button" disabled={busy} onClick={() => setOpen(false)}>
          Cancel
        </button>
      </div>
    </form>
  );
}

function OfferRow({ o, now }: { o: Offer; now: number }) {
  const next = nextWords(o.state, o.until, o.test_due, now);
  return (
    <div className="set-item">
      <div className="set-item-main">
        <p className="sc-name">
          <strong>{o.name}</strong> <span className="ops-tag">{o.group === "person" ? "for you" : "for everyone"}</span> <SearchPill state={o.state} />
          {next && <span className="ops-small">{next}</span>}
        </p>
        <p className="set-hint">
          Left: {leftWords(o.left, undefined)} · {o.searches} search{o.searches === 1 ? "" : "es"} of yours this month
        </p>
      </div>
    </div>
  );
}

/** Settings → Web search. */
export function WebSearchSettings({ onSignedOut }: { onSignedOut: () => void }) {
  const [loaded, reload, put] = useLoaded<SearchView>(readSearch, onSignedOut);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  if (loaded.state !== "ready") {
    return (
      <Section title="Web search">
        <Waiting state={loaded.state} what="Your search providers" onRetry={reload} />
      </Section>
    );
  }
  const view = loaded.data;
  const now = Date.now();

  async function act(f: () => Promise<unknown>, fallback: string, onError: (words: string) => void = setError): Promise<boolean> {
    setBusy(true);
    setError("");
    try {
      await f();
      reload();
      return true;
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else onError(said(e, fallback));
      return false;
    } finally {
      setBusy(false);
    }
  }

  const names = view.own.map((p) => p.name);
  async function move(name: string, by: -1 | 1) {
    const order = moved(names, name, by);
    if (order === names) return;
    setBusy(true);
    setError("");
    try {
      put(await orderOwn(order));
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(said(e, "The order could not be saved."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      <Section
        title="Your search providers"
        note="The search services you added. A web search tries them first, top to bottom."
        more={["Each has its own key, kept encrypted in your vault.", "A search moves on from one that is out of quota, rate limited, down or refusing its key.", "The admin may have set free quota to go first."]}
      >
        <div className="set-card">
          {view.own.length === 0 && <p className="quiet set-empty">You have none of your own. Searches use the admin's, below, if there are any.</p>}
          {view.own.map((p, i) => (
            <OwnRow key={p.name} p={p} first={i === 0} last={i === view.own.length - 1} kinds={view.kinds} busy={busy} onAct={act} onMove={(by) => void move(p.name, by)} />
          ))}
        </div>
        <AddOwn kinds={view.kinds} onAdded={reload} onSignedOut={onSignedOut} />
      </Section>
      <Section title="From the admin" note="Providers the admin set up, tried after your own."
        more={["You see each by name and state. The admin manages them and their keys."]}>
        {view.offered_problem && <p className="form-error">{view.offered_problem}</p>}
        <div className="set-card">
          {view.offered.length === 0 && !view.offered_problem && <p className="quiet set-empty">The admin has set up none for you.</p>}
          {view.offered.map((o) => (
            <OfferRow key={o.name} o={o} now={now} />
          ))}
        </div>
      </Section>
    </>
  );
}

/** Operations: every search provider the person uses. read changes when the page reads again. */
export function SearchWatch({ read }: { read: number }) {
  const [view, setView] = useState<SearchView | null>(null);
  useEffect(() => {
    let live = true;
    readSearch().then(
      (v) => live && setView(v),
      () => live && setView(null),
    );
    return () => {
      live = false;
    };
  }, [read]);
  if (!view || view.own.length + view.offered.length === 0) return null;
  const now = Date.now();
  return (
    <section className="ops-section" aria-label="Web search">
      <h2 className="ops-over">Web search</h2>
      <div className="set-card ops-table-wrap" tabIndex={0} role="region" aria-label="Web search, a table">
        <table className="ops-table">
          <thead>
            <tr>
              <th>Provider</th>
              <th>Whose</th>
              <th>State</th>
              <th>Quota left</th>
              <th>Your searches this month</th>
            </tr>
          </thead>
          <tbody>
            {view.own.map((p) => (
              <tr key={`own-${p.name}`}>
                <td className="ops-name">{needsAttention(p.state, p.enabled) ? <Link to="/settings/web-search">{p.name}</Link> : p.name}</td>
                <td>Yours</td>
                <td>
                  <SearchPill state={p.state} enabled={p.enabled} /> <span className="ops-small">{p.enabled ? nextWords(p.state, p.until, p.test_due, now) : ""}</span>
                </td>
                <td className="ops-mono">{leftWords(p.left, p.left_from, p.monthly_quota)}</td>
                <td className="ops-mono">{p.searches}</td>
              </tr>
            ))}
            {view.offered.map((o) => (
              <tr key={`admin-${o.name}`}>
                <td className="ops-name">{o.name}</td>
                <td>The admin's, {o.group === "person" ? "for you" : "for everyone"}</td>
                <td>
                  <SearchPill state={o.state} /> <span className="ops-small">{nextWords(o.state, o.until, o.test_due, now)}</span>
                </td>
                <td className="ops-mono">{leftWords(o.left, undefined)}</td>
                <td className="ops-mono">{o.searches}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className="ops-small">A provider out of quota or refusing its key links to where it is changed. The admin's are changed by the admin. Change your own in Settings, under Web search.</p>
    </section>
  );
}
