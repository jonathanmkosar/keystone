// The admin account's view screens (P15-04). No mockup draws them: they
// follow the admin's other settings screens, and are provisional.
//
//   /admin/people/{id}/views   A person, Views: their set, and each view,
//                              added or taken away for them alone
//   /admin/view-sets           View sets (AdminViewSets.tsx)
//
// A person with nothing chosen is on full and has everything.
// docs/architecture/views.md.

import { useEffect, useState, type ReactNode } from "react";
import { ApiError } from "./api";
import { changePersonSetting, listPeople } from "./adminSettingsCalls";
import { AdminViewSets } from "./AdminViewSets";
import { standingOf, switched } from "./adminViewRules";
import { readPersonViews, type PersonView, type PersonViews } from "./adminViewsCalls";
import { Mark } from "./Mark";
import { said, Section, useLoaded, Waiting } from "./SettingsParts";
import "./admin-settings.css";
import "./views.css";

const personPath = /^\/admin\/people\/([a-f0-9]{16})\/views\/?$/;

/** Whether a path is one of these screens. */
export function isAdminViewsPath(path: string): boolean {
  return path === "/admin/view-sets" || personPath.test(path);
}

function Frame({ here, children }: { here: "people" | "view-sets"; children: ReactNode }) {
  const tab = (to: string, id: string, label: string) => (
    <a className={here === id ? "set-tab active" : "set-tab"} aria-current={here === id ? "page" : undefined} href={to}>
      {label}
    </a>
  );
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
          {tab("/admin", "overview", "Overview")}
          {tab("/admin/people", "people", "People")}
          {tab("/admin/view-sets", "view-sets", "View sets")}
          {tab("/admin/settings", "settings", "Settings")}
        </nav>
      </header>
      <main className="settings as-main">{children}</main>
    </div>
  );
}

const standingWords = { set: "As the set says", added: "Added", removed: "Taken away" } as const;

/** /admin/people/{id}/views: what one person is given. */
function PersonViewsScreen({ id, onSignedOut }: { id: string; onSignedOut: () => void }) {
  const [loaded, reload, put] = useLoaded<PersonViews>(() => readPersonViews(id), onSignedOut);
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [told, setTold] = useState("");
  useEffect(() => {
    listPeople().then(
      (people) => setName(people.find((p) => p.id === id)?.name ?? ""),
      () => undefined,
    );
  }, [id]);

  async function change(values: [key: string, value: string | null][], words: string) {
    if (busy) return;
    setBusy(true);
    setError("");
    setTold("");
    try {
      for (const [key, value] of values) await changePersonSetting(id, key, value);
      setTold(words);
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") return onSignedOut();
      setError(said(e, "The person's views could not be changed."));
    } finally {
      setBusy(false);
    }
    try {
      put(await readPersonViews(id)); // what is so now, after one change of two failed too
    } catch {
      reload();
    }
  }

  const head = (
    <Section
      title={name ? `Views for ${name}` : "A person's views"}
      note="The parts of Keystone this person has."
        more={["A view that is off is off: its screens are not drawn, its routes are refused and its tools are not offered.", "Without Scheduled, their schedules are kept and held.", "Each read and each change is in their own log."]}
    >
      <p>
        <a href="/admin/people">All people</a> · <a href="/admin/view-sets">View sets</a> · <a href={`/admin/people/${encodeURIComponent(id)}/settings`}>Their settings</a>
      </p>
    </Section>
  );
  if (loaded.state !== "ready") {
    return (
      <>
        {head}
        <Waiting state={loaded.state} what="This person's views" onRetry={reload} />
      </>
    );
  }
  const p = loaded.data;
  const row = (v: PersonView) => {
    const standing = standingOf(p, v.id);
    const label = `vw-${v.id}`;
    return (
      <li key={v.id} className={v.parent ? "vw-row is-under" : "vw-row"} data-view={v.id}>
        <span className="vw-name" id={label}>
          {v.label}
        </span>
        <span className="vw-tag">{v.always ? "Always on" : standingWords[standing]}</span>
        <span className="vw-acts">
          <button
            type="button"
            role="switch"
            aria-checked={v.on}
            aria-labelledby={label}
            className={v.on ? "set-switch is-on" : "set-switch"}
            disabled={busy || v.always}
            onClick={() => {
              const next = switched(p, v, !v.on);
              const values: [string, string | null][] = [];
              if (next.add !== null) values.push(["views.add", next.add === "" ? null : next.add]);
              if (next.remove !== null) values.push(["views.remove", next.remove === "" ? null : next.remove]);
              void change(values, `${v.label} is ${v.on ? "off" : "on"}.`);
            }}
          >
            <span className="set-switch-knob" />
          </button>
        </span>
      </li>
    );
  };
  return (
    <>
      {head}
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      <p className="offscreen" role="status">
        {told}
      </p>
      <section className="set-card set-stack">
        <label className="vw-pick">
          <span className="vw-name">View set</span>
          <select className="input sg-select" value={p.set} disabled={busy} onChange={(e) => void change([["views.set", e.target.value]], `The view set is ${e.target.value}.`)}>
            {p.set_missing && (
              <option value={p.set} disabled>
                {p.set} (gone)
              </option>
            )}
            {p.sets.map((s) => (
              <option key={s} value={s}>
                {s}
              </option>
            ))}
          </select>
        </label>
        {p.set_missing && (
          <p className="as-banner" role="status">
            No set is called {p.set} now. Until you choose another, this person has chats, Settings and what you added.
          </p>
        )}
      </section>
      <ul className="set-card vw-list" aria-label="Views">
        {p.views.map(row)}
      </ul>
    </>
  );
}

/** The screen for a path of these. */
export function AdminViewsPage({ path, onSignedOut }: { path: string; onSignedOut: () => void }) {
  const m = personPath.exec(path);
  return m ? (
    <Frame here="people">
      <PersonViewsScreen id={m[1]} onSignedOut={onSignedOut} />
    </Frame>
  ) : (
    <Frame here="view-sets">
      <AdminViewSets onSignedOut={onSignedOut} />
    </Frame>
  );
}
