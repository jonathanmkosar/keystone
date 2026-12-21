import { useState, type ReactNode } from "react";
import { Link } from "react-router";
import { ApiError, resetSetting, type FixedRule, type Setting } from "./api";
import { Icon } from "./Icon";
import { said } from "./SettingsParts";
import { SettingRow } from "./SettingRow";
import { leftOut } from "./views"; // P15-04: a page of a view that is off or hidden is not listed
import { useViews } from "./viewsCalls";
import {
  changedSettings,
  changeOf,
  crumbOf,
  rowOf,
  searchSettings,
  sectionView,
  wordsOf,
  type Group,
  type SettingsSection,
} from "./settingsView";

// The settings sections (P10-18): one short page for each section, with its
// everyday settings first and the rest folded behind Advanced; the results
// of a search across every setting; and What you changed. What each shows
// is worked out in settingsView.ts, which has the tests; this file draws it.
// docs/architecture/settings-screens.md describes the screens, and decision
// 0995 says why they are these.

export type SettingsData = { settings: Setting[]; rules: FixedRule[] };

type Common = {
  data: SettingsData;
  /** Puts a setting the server sent back in place of the one shown. */
  onChanged: (s: Setting) => void;
  onSignedOut: () => void;
};

/** Settings under their plain headings, each group a card of rows; one group needs no heading. */
function Groups({ groups, heads, onChanged, onSignedOut }: { groups: Group<Setting>[]; heads: boolean; onChanged: (s: Setting) => void; onSignedOut: () => void }) {
  return (
    <>
      {groups.map((g) => (
        <section key={g.heading} className="sg-group" aria-label={g.heading}>
          {heads && <h4 className="sg-group-name">{g.heading}</h4>}
          <div className="set-card">
            {g.settings.map((s) => (
              <SettingRow key={s.key} setting={s} onChanged={onChanged} onSignedOut={onSignedOut} />
            ))}
          </div>
        </section>
      ))}
    </>
  );
}

/** A section's own screens, such as Models and keys, as rows that open them. */
function Pages({ section }: { section: SettingsSection }) {
  const views = useViews();
  const pages = section.pages.filter((p) => !leftOut(views, p.leaves ? p.to : `/settings/${p.to}`));
  if (pages.length === 0) return null;
  return (
    <ul className="set-list sx-pages" aria-label={`Pages of ${section.name}`}>
      {pages.map((p) => (
        <li key={p.to}>
          <Link to={p.leaves ? p.to : `/settings/${p.to}`} className="set-list-row sx-page">
            <span className="sx-page-text">
              <span className="sx-page-name">{p.label}</span>
              <span className="sx-page-line">{p.line}</span>
            </span>
            <span className="set-list-end">
              <Icon name={p.leaves ? "open" : "caret"} size={16} />
            </span>
          </Link>
        </li>
      ))}
    </ul>
  );
}

type SectionProps = Common & {
  section: SettingsSection;
  /** What the section draws its own way, under its name: the profile, the theme tiles, the tools' approvals. */
  top?: ReactNode;
  /** What it draws after its everyday rows: Location's access. */
  after?: ReactNode;
};

/**
 * One section: its name and line, an All / Changed switch, its own screens,
 * its everyday rows, and Advanced folded with a line on what is inside.
 * Opened, Advanced stays open until the page is left: the section is drawn
 * afresh, with Advanced folded, each time it is opened.
 */
export function SectionScreen({ data, onChanged, onSignedOut, section, top, after }: SectionProps) {
  const [onlyChanged, setOnlyChanged] = useState(false);
  const [advancedOpen, setAdvancedOpen] = useState(false);
  const [installOpen, setInstallOpen] = useState(false);
  const full = sectionView(data.settings, section.id);
  const view = onlyChanged ? sectionView(data.settings, section.id, true) : full;
  const own = full.everyday.length + full.advancedCount;
  const system = section.id === "system";
  const showAdvanced = onlyChanged || advancedOpen;

  return (
    <div className="sx-section">
      <div className="sx-head">
        <div className="sx-head-text">
          <h2 className="sx-title">{section.name}</h2>
          <p className="set-note">{section.note}</p>
        </div>
        {own > 0 && (
          <div className="sx-show" role="group" aria-label="Show">
            <button type="button" className={onlyChanged ? "sx-show-b" : "sx-show-b is-on"} aria-pressed={!onlyChanged} onClick={() => setOnlyChanged(false)}>
              All
            </button>
            <button type="button" className={onlyChanged ? "sx-show-b is-on" : "sx-show-b"} aria-pressed={onlyChanged} onClick={() => setOnlyChanged(true)}>
              Changed ({full.changed})
            </button>
          </div>
        )}
      </div>

      {!onlyChanged && top}
      {!onlyChanged && <Pages section={section} />}

      {onlyChanged && full.changed === 0 && <p className="quiet">Nothing in {section.name} differs from Keystone&rsquo;s defaults.</p>}

      {view.everyday.length > 0 && (
        <section className="sg-group" aria-labelledby={`sx-everyday-${section.id}`}>
          <h3 className="sx-group-name" id={`sx-everyday-${section.id}`}>
            Everyday
          </h3>
          <div className="set-card">
            {view.everyday.map((s) => (
              <SettingRow key={s.key} setting={s} onChanged={onChanged} onSignedOut={onSignedOut} />
            ))}
          </div>
        </section>
      )}

      {!onlyChanged && after}

      {view.advancedCount > 0 && (
        <section className="sx-advanced" aria-label="Advanced">
          {onlyChanged ? (
            <h3 className="sx-group-name">Advanced</h3>
          ) : (
            <button type="button" className={advancedOpen ? "sx-fold is-open" : "sx-fold"} aria-expanded={advancedOpen} onClick={() => setAdvancedOpen(!advancedOpen)}>
              <Icon name="chevron" size={16} />
              <span className="sx-fold-text">
                <span className="sx-fold-name">
                  Advanced <span className="sx-fold-n">· {full.advancedCount === 1 ? "1 setting" : `${full.advancedCount} settings`}</span>
                </span>
                {!advancedOpen && <span className="sx-fold-line">{full.preview}</span>}
              </span>
            </button>
          )}
          {showAdvanced && <Groups groups={view.advanced} heads={view.advanced.length > 1} onChanged={onChanged} onSignedOut={onSignedOut} />}
        </section>
      )}

      {system && !onlyChanged && (
        <>
          <section className="sx-info" aria-labelledby="sx-install">
            <h3 className="sx-group-name" id="sx-install">
              Set for the whole install
            </h3>
            <p className="set-note">These are the admin&rsquo;s to change, for everyone or for each person. They are shown so you can see what this install runs with.</p>
            <div>
              <button type="button" className={installOpen ? "button sg-all is-open" : "button sg-all"} aria-expanded={installOpen} onClick={() => setInstallOpen(!installOpen)}>
                <Icon name="chevron" size={16} />
                {installOpen ? "Hide them" : `Show the ${full.installCount} settings`}
              </button>
            </div>
            {installOpen && <Groups groups={full.install} heads onChanged={onChanged} onSignedOut={onSignedOut} />}
          </section>
          <section className="sx-info" aria-labelledby="sx-rules">
            <h3 className="sx-group-name" id="sx-rules">
              Fixed rules
            </h3>
            <p className="set-note">Four rules that are not settings. Nothing in Settings, and nothing an admin can do, switches one off.</p>
            <div className="set-card">
              {data.rules.map((r) => (
                <div key={r.key} className="set-item">
                  <div className="set-item-main">
                    <span className="set-plain">{r.rule}</span>
                  </div>
                  <span className="set-pill is-ok">Always on</span>
                </div>
              ))}
            </div>
          </section>
        </>
      )}

      {!system && (
        <p className="set-hint sx-foot">
          What is set for the whole install, and the fixed rules no setting turns off, are under <Link to="/settings/system">System and limits</Link>.
        </p>
      )}
    </div>
  );
}

/**
 * What a search finds across every setting: each with where it lives, a tag
 * when it is Advanced or the admin's, the words lit, and its control where
 * it is, so it is changed without leaving the results.
 */
export function SearchResults({ data, onChanged, onSignedOut, query }: Common & { query: string }) {
  const hits = searchSettings(data.settings, query);
  const words = wordsOf(query);
  const q = query.trim();
  const found = hits.length === 0 ? `No setting matches “${q}”` : hits.length === 1 ? `1 setting matches “${q}”` : `${hits.length} settings match “${q}”`;
  return (
    <div className="sx-section">
      <div className="sx-head">
        <div className="sx-head-text">
          {/* A heading with role="status" is no longer a heading: the count is said by a hidden line of its own. */}
          <h2 className="sx-title">{found}</h2>
          <p className="offscreen" role="status">
            {found}
          </p>
          <p className="set-note">
            Names, descriptions and Advanced settings are all searched.{hits.length > 0 ? " Change a setting right here, or open its section." : " Try fewer words, or other ones."}
          </p>
        </div>
      </div>
      {hits.length > 0 && (
        <div className="set-card">
          {hits.map((h) => (
            <SettingRow
              key={h.setting.key}
              setting={h.setting}
              onChanged={onChanged}
              onSignedOut={onSignedOut}
              words={words}
              crumb={h.crumb}
              tag={!h.setting.changeable ? "Set by the admin" : h.tier === "advanced" ? "Advanced" : undefined}
            />
          ))}
        </div>
      )}
    </div>
  );
}

/** One changed setting: where it lives, its name, the default it was and the value it is now, and Reset. */
function ChangedRow({ setting, busy, onReset }: { setting: Setting; busy: boolean; onReset: () => void }) {
  const row = rowOf(setting);
  const c = changeOf(setting);
  return (
    <div className="sx-changed" data-setting={setting.key}>
      <span className="sg-crumb">{crumbOf(setting)}</span>
      <span className="sx-changed-name">{row.title}</span>
      <div className="sx-diff">
        <span className="sx-was">
          <span className="sx-sr">Default: </span>
          {c.was}
        </span>
        <span aria-hidden="true">→</span>
        <span className="sx-now">
          <span className="sx-sr">Now: </span>
          {c.now}
        </span>
        <button type="button" className="button set-small sx-reset" disabled={busy} onClick={onReset}>
          Reset
        </button>
      </div>
    </div>
  );
}

/**
 * Every setting of the person's own that differs from its default, the
 * default and the value side by side, each with Reset, and Reset all, which
 * asks once first. Settings set for the whole install are not listed.
 */
export function ChangedScreen({ data, onChanged, onSignedOut }: Common) {
  const [busy, setBusy] = useState(false);
  const [asking, setAsking] = useState(false);
  const [error, setError] = useState("");
  const changed = changedSettings(data.settings);

  async function reset(list: Setting[]) {
    setBusy(true);
    setError("");
    try {
      for (const s of list) onChanged(await resetSetting(s.key));
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(said(e, "A setting could not be reset."));
    } finally {
      setBusy(false);
      setAsking(false);
    }
  }

  const n = changed.length;
  return (
    <div className="sx-section">
      <div className="sx-head">
        <div className="sx-head-text">
          <h2 className="sx-title">What you changed</h2>
          <p className="set-note">
            {n === 0 ? "Every setting of yours is as Keystone ships it." : n === 1 ? "One setting differs from Keystone’s defaults. Everything else is as shipped." : `${n} settings differ from Keystone’s defaults. Everything else is as shipped.`}
          </p>
        </div>
      </div>
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      {n > 0 && (
        <div className="set-card">
          {changed.map((s) => (
            <ChangedRow key={s.key} setting={s} busy={busy} onReset={() => void reset([s])} />
          ))}
        </div>
      )}
      {n > 0 &&
        (asking ? (
          <div className="sx-confirm" role="group" aria-label="Reset all">
            <p className="set-plain">
              Put {n === 1 ? "this setting" : `all ${n} settings`} back to the defaults? Your own values are not kept.
            </p>
            <div className="set-row">
              <button type="button" className="button button-danger" disabled={busy} onClick={() => void reset(changed)}>
                Reset {n === 1 ? "it" : `all ${n}`}
              </button>
              <button type="button" className="button" disabled={busy} onClick={() => setAsking(false)}>
                Keep them
              </button>
            </div>
          </div>
        ) : (
          <button type="button" className="sx-reset-all" disabled={busy} onClick={() => setAsking(true)}>
            {n === 1 ? "Reset it to the default" : `Reset all ${n} to the defaults`}
          </button>
        ))}
      <p className="set-hint">Reset all asks once before it changes anything. Settings set for the whole install are not listed here, because only an admin changes them.</p>
    </div>
  );
}
