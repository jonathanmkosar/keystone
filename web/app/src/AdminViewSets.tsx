// The admin's View sets (P15-04), at /admin/view-sets: each named set with
// its views. full is every view and is only read; simple can be changed and
// put back as shipped; the admin's own can be made, changed and removed.
// Provisional: no mockup draws it. docs/architecture/views.md.

import { useState, type FormEvent } from "react";
import { ApiError } from "./api";
import { nameProblem } from "./adminViewRules";
import { listViewSets, putViewSet, removeViewSet, type ViewInfo, type ViewSet, type ViewSets } from "./adminViewsCalls";
import { said, Section, useLoaded, Waiting } from "./SettingsParts";

/** The views as boxes to tick. Chats and Settings are in every set. */
function Boxes({ views, on, disabled, onChange }: { views: ViewInfo[]; on: string[]; disabled: boolean; onChange: (ids: string[]) => void }) {
  return (
    <ul className="vw-boxes">
      {views.map((v) => (
        <li key={v.id}>
          <label className="vw-box">
            <input
              type="checkbox"
              checked={v.always || on.includes(v.id)}
              disabled={disabled || v.always}
              onChange={(e) => onChange(e.target.checked ? [...on, v.id] : on.filter((x) => x !== v.id))}
            />
            <span>
              <span className="vw-name">{v.label}</span>
              <span className="vw-note">{v.note}</span>
            </span>
          </label>
        </li>
      ))}
    </ul>
  );
}

type Run = (work: () => Promise<ViewSets>, words: string) => Promise<boolean>;

function SetCard({ set, views, busy, run }: { set: ViewSet; views: ViewInfo[]; busy: boolean; run: Run }) {
  const [draft, setDraft] = useState<string[] | null>(null);
  const names = views.filter((v) => set.views.includes(v.id)).map((v) => v.label);
  return (
    <section className="set-card set-stack" aria-label={`The set ${set.name}`} data-set={set.name}>
      <div className="vw-head">
        <h3 className="vw-name">{set.name}</h3>
        {set.fixed ? <span className="vw-tag">Every view, always</span> : set.changed ? <span className="vw-tag">Changed</span> : set.shipped && <span className="vw-tag">As shipped</span>}
        <span className="vw-acts">
          {!set.fixed && draft === null && (
            <button type="button" className="button set-small" disabled={busy} onClick={() => setDraft(set.views)}>
              Change
            </button>
          )}
          {!set.fixed && draft === null && (!set.shipped || set.changed) && (
            <button
              type="button"
              className="button set-small"
              disabled={busy}
              onClick={() => {
                if (!set.shipped && !window.confirm(`Remove the set ${set.name}? Anyone still on it keeps only chats, Settings and what you added for them, until you choose another set.`)) return;
                void run(() => removeViewSet(set.name), set.shipped ? `${set.name} is as shipped.` : `${set.name} is removed.`);
              }}
            >
              {set.shipped ? "Put back as shipped" : "Remove"}
            </button>
          )}
        </span>
      </div>
      {draft === null ? (
        <p className="set-hint">{names.join(", ")}</p>
      ) : (
        <>
          <Boxes views={views} on={draft} disabled={busy} onChange={setDraft} />
          <div className="set-row">
            <button
              type="button"
              className="button button-primary"
              disabled={busy}
              onClick={async () => {
                if (await run(() => putViewSet(set.name, draft), `${set.name} is saved.`)) setDraft(null);
              }}
            >
              Save
            </button>
            <button type="button" className="button" disabled={busy} onClick={() => setDraft(null)}>
              Cancel
            </button>
          </div>
        </>
      )}
    </section>
  );
}

export function AdminViewSets({ onSignedOut }: { onSignedOut: () => void }) {
  const [loaded, reload, put] = useLoaded<ViewSets>(listViewSets, onSignedOut);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [told, setTold] = useState("");
  const [name, setName] = useState("");
  const [picked, setPicked] = useState<string[]>([]);

  const run: Run = async (work, words) => {
    setBusy(true);
    setError("");
    setTold("");
    try {
      put(await work());
      setTold(words);
      return true;
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(said(e, "The set could not be changed."));
      return false;
    } finally {
      setBusy(false);
    }
  };

  if (loaded.state !== "ready") {
    return (
      <Section title="View sets">
        <Waiting state={loaded.state} what="The view sets" onRetry={reload} />
      </Section>
    );
  }
  const { views, sets } = loaded.data;
  const wrong = nameProblem(name, sets.map((s) => s.name));

  async function make(e: FormEvent) {
    e.preventDefault();
    if (name === "" || wrong !== "") return;
    if (await run(() => putViewSet(name, picked), `${name} is made.`)) {
      setName("");
      setPicked([]);
    }
  }

  return (
    <>
      <Section
        title="View sets"
        note="A named list of the parts of Keystone a person has."
        more={["Everyone is on full until you choose another set for them, on their own page.", "A change to a set reaches everyone on it at their next step."]}
      >
        <p>
          <a href="/admin/people">Choose a person's set</a>
        </p>
      </Section>
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      <p className="offscreen" role="status">
        {told}
      </p>
      {sets.map((s) => (
        <SetCard key={s.name} set={s} views={views} busy={busy} run={run} />
      ))}
      <form className="set-card set-stack" onSubmit={make} aria-label="A new set">
        <h3 className="vw-name">A new set</h3>
        <label className="vw-pick">
          <span>Name</span>
          <input className="input" value={name} autoComplete="off" autoCapitalize="off" spellCheck={false} placeholder="family" aria-invalid={wrong !== ""} onChange={(e) => setName(e.target.value.trim())} />
        </label>
        {wrong && <p className="set-hint">{wrong}</p>}
        <Boxes views={views} on={picked} disabled={busy} onChange={setPicked} />
        <div>
          <button type="submit" className="button button-primary" disabled={busy || name === "" || wrong !== ""}>
            Make the set
          </button>
        </div>
      </form>
    </>
  );
}
