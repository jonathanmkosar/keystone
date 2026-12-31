import { useEffect, useId, useRef, useState, type FormEvent, type ReactNode, type RefObject } from "react";
import { Link, Navigate, Route, Routes, useLocation } from "react-router";
import {
  addModel,
  ApiError,
  deleteSecret,
  listModels,
  listSecrets,
  listSettings,
  readProfile,
  removeModel,
  replaceModel,
  setSecret,
  writeProfile,
  type ModelEntry,
  type ModelRegistry,
  type Person,
  type Profile,
  type Provider,
  type RegisteredModel,
  type SecretName,
  type Setting,
} from "./api";
import { ApprovalSettings } from "./ApprovalSettings";
import { ConnectorSettings } from "./ConnectorSettings";
import { Icon } from "./Icon";
import { ModelPaste } from "./ModelPaste"; // a model, or several, pasted as JSON (decision 1087)
import { LocationAccess } from "./LocationAccess"; // P10-08: Location, the answer for get_location
import { said, Section, sentence, useLoaded, Waiting, type Loaded } from "./SettingsParts";
import { ChangedScreen, SearchResults, SectionScreen, type SettingsData } from "./SettingsSections";
import { StyleSettings } from "./StyleSettings";
import type { ThemeChoice } from "./theme";
import { abilityNotes, keyWarning, modelDetails, otherProvider, priceSentence, providerOf, tickAbility, whereSentence, whereTag } from "./modelWords"; // a model's row in plain words (decision 1016)
import { levelName, levelOrder, sortLevels } from "./thinkingWords"; // the model form's thinking levels (P10-17)
import { UsageSettings } from "./UsageSettings";
import { MenusSettings } from "./SettingsMenus"; // what the menus show and their order (P15-04), a page of Appearance
import { ViewGuard } from "./ViewGuard"; // P15-04: a page of a view the person does not have says so
import { leftOut } from "./views";
import { useViews } from "./viewsCalls";
import { ShareSettings } from "./ShareSettings";
import { AdminAccessSettings } from "./AdminAccessSettings";
import { AccountSettings } from "./AccountSettings"; // P2-07
import { WebSearchSettings } from "./WebSearchSettings"; // your search providers and the admin's you get (P7-08)
import { PhotoSettings } from "./PhotoSettings"; // how large a photo goes to a model (P9-06), a page of Models and thinking
import { appearanceNote, computerWidth, screenOf, signOutLabel, themeTiles, tilesFor, type Theme } from "./settingsHome";
import {
  backOf,
  changedCounts,
  changedSettings,
  generalTarget,
  hitCounts,
  searchSettings,
  sectionById,
  sectionGroups,
  sectionOfScreen,
  sectionsIn,
  type SectionId,
} from "./settingsView";
import "./settings-home.css";

// Settings (P11-01, P10-16, P10-18): about ten short sections in four
// groups, a search across every setting, and What you changed. With room the
// sections are a sidebar beside the open one; on a phone the list of
// sections or one section with a way back (decision 0995). A section shows
// its everyday settings first and folds the rest behind Advanced; the pages
// of their own (Models and keys, Styles, Connectors, Usage...) are opened
// from their section. settingsView.ts holds the sections and works out what
// each shows, and its tests hold it; settingsHome.ts holds the routes and
// the theme tiles. docs/architecture/settings-screens.md describes them.
// Every server call they make is in api.ts.

type Props = {
  person: Person;
  theme: ThemeChoice;
  /** Wears a theme and keeps it with the person's settings. */
  onTheme: (c: ThemeChoice) => void;
  /** Called when a call finds the session has ended. */
  onSignedOut: () => void;
  /** Signs the person out: App's own sign-out, the one the sidebar calls (decision 0979). */
  onSignOut: () => void;
};

/** What every section is drawn with: the settings once read, and how a change is put back. */
type Shared = {
  loaded: Loaded<SettingsData>;
  reload: () => void;
  onChanged: (s: Setting) => void;
  onSignedOut: () => void;
};

/** The settings sidebar, sections and screens, under /settings. */
export function Settings(props: Props) {
  const { pathname, hash } = useLocation();
  const screen = screenOf(pathname);
  const top = useRef<HTMLDivElement>(null);
  const searchBox = useRef<HTMLInputElement>(null);
  const [loaded, reload, put] = useLoaded<SettingsData>(listSettings, props.onSignedOut);
  const [query, setQuery] = useState("");
  const searching = query.trim() !== "";
  const data = loaded.state === "ready" ? loaded.data : null;

  // A screen opened from the list starts at its top, wherever the list was
  // scrolled to; opening one ends a search.
  useEffect(() => {
    setQuery("");
    const scroller = top.current?.closest(".content");
    if (scroller && scroller.scrollTop > 0) scroller.scrollTo({ top: 0 });
  }, [pathname]);

  // On a computer, / goes to the search, unless the person is typing.
  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key !== "/" || e.ctrlKey || e.metaKey || e.altKey) return;
      const t = e.target as HTMLElement | null;
      if (t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName))) return;
      if (!window.matchMedia(`(min-width: ${computerWidth}px)`).matches) return;
      e.preventDefault();
      searchBox.current?.focus();
    }
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);

  function changed(next: Setting) {
    if (data) put({ ...data, settings: data.settings.map((s) => (s.key === next.key ? next : s)) });
  }
  const shared: Shared = { loaded, reload, onChanged: changed, onSignedOut: props.onSignedOut };
  const back = backOf(screen);
  const where = searching ? "has-screen is-searching" : screen === "" ? "at-home" : "has-screen";

  return (
    <div ref={top} className="settings set-wrap">
      {/* The page's one h1, for a screen reader. The word the list shows is
          hidden with the list on a phone once a section is open, so it is
          not the heading. */}
      <h1 className="offscreen">Settings</h1>
      <div className={`set-split ${where}`}>
        <Sidebar {...props} data={data} query={query} onQuery={setQuery} searchBox={searchBox} screen={screen} />
        <div className="set-screen">
          {!searching && (
            <div className="set-bar">
              <Link to={back.to} className={back.to === "/settings" ? "set-back" : "set-back is-up"}>
                <Icon name="back" size={20} />
                {back.label}
              </Link>
              <Link to="/settings" className="set-search-jump" aria-label="Search settings">
                <Icon name="search" size={18} />
              </Link>
            </div>
          )}
          {searching ? (
            data ? (
              <SearchResults data={data} onChanged={changed} onSignedOut={props.onSignedOut} query={query} />
            ) : (
              <Waiting state={loaded.state === "failed" ? "failed" : "loading"} what="The settings" onRetry={reload} />
            )
          ) : (
            <ViewGuard inSettings>
            <Routes>
              <Route index element={<Pick />} />
              <Route path="profile" element={<SectionPage id="profile" shared={shared} top={<ProfileScreen {...props} />} after={<LocationAccess onSignedOut={props.onSignedOut} />} />} />
              <Route path="appearance" element={<SectionPage id="appearance" shared={shared} top={<Appearance {...props} />} />} />
              <Route path="chats" element={<SectionPage id="chats" shared={shared} />} />
              <Route path="approvals" element={<SectionPage id="approvals" shared={shared} top={<ApprovalSettings onSignedOut={props.onSignedOut} />} />} />
              <Route path="thinking" element={<SectionPage id="thinking" shared={shared} />} />
              <Route path="memory" element={<SectionPage id="memory" shared={shared} />} />
              <Route path="tools" element={<SectionPage id="tools" shared={shared} />} />
              <Route path="schedules" element={<SectionPage id="schedules" shared={shared} />} />
              <Route path="connections" element={<SectionPage id="connections" shared={shared} />} />
              <Route path="brief" element={<SectionPage id="brief" shared={shared} />} />
              <Route path="money" element={<SectionPage id="money" shared={shared} />} />
              <Route path="activity" element={<SectionPage id="activity" shared={shared} />} />
              <Route path="system" element={<SectionPage id="system" shared={shared} />} />
              <Route path="changed" element={<ChangedPage shared={shared} />} />
              <Route path="menus" element={<MenusSettings onSignedOut={props.onSignedOut} />} />
              <Route path="models" element={<ModelsAndKeys {...props} />} />
              <Route path="photos" element={<PhotoSettings onSignedOut={props.onSignedOut} />} />
              <Route path="connectors" element={<ConnectorSettings onSignedOut={props.onSignedOut} />} />
              <Route path="connectors/google" element={<ConnectorSettings onSignedOut={props.onSignedOut} />} />
              <Route path="web-search" element={<WebSearchSettings onSignedOut={props.onSignedOut} />} />
              <Route path="styles" element={<StyleSettings onSignedOut={props.onSignedOut} />} />
              <Route path="skills" element={<Navigate to="/skills" replace />} />
              <Route path="hooks" element={<Navigate to="/skills/hooks" replace />} />
              <Route path="usage" element={<UsageSettings onSignedOut={props.onSignedOut} />} />
              <Route path="sharing" element={<ShareSettings onSignedOut={props.onSignedOut} />} />
              <Route path="account" element={<AccountSettings onSignedOut={props.onSignedOut} />} />
              <Route path="admin-access" element={<AdminAccessSettings onSignedOut={props.onSignedOut} />} />
              <Route path="general" element={<Navigate to={generalTarget(hash)} replace />} />
              <Route path="spend" element={<Navigate to="/settings/usage" replace />} />
              <Route path="operations" element={<Navigate to="/operations" replace />} />
              <Route path="*" element={<Navigate to="/settings" replace />} />
            </Routes>
            </ViewGuard>
          )}
        </div>
      </div>
    </div>
  );
}

// The sidebar

type SidebarProps = Props & {
  data: SettingsData | null;
  query: string;
  onQuery: (q: string) => void;
  searchBox: RefObject<HTMLInputElement | null>;
  /** The open screen: its section is lit. */
  screen: string;
};

/**
 * The search, What you changed, the sections in their four groups, and Sign
 * out. With room it stays beside the open section; on a phone it is the
 * first screen. While a search is typed each section says how many settings
 * it found, and a section that found none fades.
 */
function Sidebar({ person, theme, onSignOut, data, query, onQuery, searchBox, screen }: SidebarProps) {
  const views = useViews(); // P15-04: a section whose view is off or hidden is not listed
  const searching = query.trim() !== "";
  const lit = sectionOfScreen(screen);
  const hits = data && searching ? hitCounts(searchSettings(data.settings, query)) : {};
  const changedBy = data ? changedCounts(data.settings) : {};
  const nChanged = data ? changedSettings(data.settings).length : 0;
  const values: Partial<Record<SectionId, string>> = {
    profile: person.name,
    appearance: themeTiles.find((t) => t.value === theme)?.label ?? "",
  };
  return (
    <nav className="set-home" aria-label="Settings sections">
      <div className="page-title" aria-hidden="true">
        Settings
      </div>
      <div className="set-search" role="search">
        <Icon name="search" size={18} />
        <input
          ref={searchBox}
          type="search"
          className="input"
          placeholder="Search all settings"
          aria-label="Search all settings"
          value={query}
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
          onChange={(e) => onQuery(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Escape") onQuery("");
          }}
        />
        {query !== "" ? (
          <button type="button" className="set-search-clear" aria-label="Clear the search" onClick={() => onQuery("")}>
            <Icon name="close" size={16} />
          </button>
        ) : (
          <kbd className="set-kbd" title="Press / to search">
            /
          </kbd>
        )}
      </div>
      {nChanged > 0 && (
        <Link to="/settings/changed" className={screen === "changed" && !searching ? "set-changed is-on" : "set-changed"} aria-current={screen === "changed" && !searching ? "page" : undefined}>
          <span className="set-changed-text">
            <span className="set-changed-n">{nChanged === 1 ? "1 setting changed from the defaults" : `${nChanged} settings changed from the defaults`}</span>
            <span className="set-changed-line">See them all in one place, and reset any</span>
          </span>
          <Icon name="caret" size={16} />
        </Link>
      )}
      {sectionGroups.map((g) => (
        <section key={g} className="set-group" aria-labelledby={`set-group-${g.toLowerCase()}`}>
          <h2 className="set-group-name" id={`set-group-${g.toLowerCase()}`}>
            {g}
          </h2>
          <ul className="set-list">
            {sectionsIn(g).filter((s) => !leftOut(views, `/settings/${s.id}`)).map((s) => {
              const found = hits[s.id] ?? 0;
              const changedHere = changedBy[s.id] ?? 0;
              const cls = ["set-list-row", lit === s.id && !searching ? "active" : "", searching && found === 0 ? "is-faded" : ""].filter(Boolean).join(" ");
              return (
                <li key={s.id}>
                  <Link to={`/settings/${s.id}`} className={cls} aria-current={lit === s.id && !searching ? "page" : undefined} onClick={() => onQuery("")}>
                    <span className="set-list-icon">
                      <Icon name={s.icon} size={18} />
                    </span>
                    <span className="set-list-name">{s.name}</span>
                    {searching ? (
                      found > 0 && (
                        <span className="set-hits" aria-label={`${found} found`}>
                          {found}
                        </span>
                      )
                    ) : changedHere > 0 ? (
                      <span className="set-badge" aria-label={`${changedHere} changed`}>
                        {changedHere}
                        <span className="set-badge-word"> changed</span>
                      </span>
                    ) : (
                      values[s.id] && <span className="set-list-value">{values[s.id]}</span>
                    )}
                    <span className="set-list-end">
                      <Icon name="caret" size={16} />
                    </span>
                  </Link>
                </li>
              );
            })}
          </ul>
        </section>
      ))}
      <div className="set-group set-foot">
        <ul className="set-list">
          <li>
            <button type="button" className="set-list-row set-signout" onClick={onSignOut}>
              <span className="set-list-icon">
                <Icon name="signout" size={20} />
              </span>
              <span className="set-list-name">{signOutLabel}</span>
            </button>
          </li>
        </ul>
      </div>
    </nav>
  );
}

// The sections

/** One section, once the settings are read. It is drawn afresh for each section, so Advanced starts folded. */
function SectionPage({ id, shared, top, after }: { id: SectionId; shared: Shared; top?: ReactNode; after?: ReactNode }) {
  const section = sectionById(id)!;
  const { loaded, reload, onChanged, onSignedOut } = shared;
  if (loaded.state !== "ready") {
    return (
      <div className="sx-section">
        <div className="sx-head">
          <div className="sx-head-text">
            <h2 className="sx-title">{section.name}</h2>
            <p className="set-note">{section.note}</p>
          </div>
        </div>
        {top}
        <Waiting state={loaded.state} what="The settings" onRetry={reload} />
      </div>
    );
  }
  return <SectionScreen key={id} section={section} data={loaded.data} onChanged={onChanged} onSignedOut={onSignedOut} top={top} after={after} />;
}

function ChangedPage({ shared }: { shared: Shared }) {
  const { loaded, reload, onChanged, onSignedOut } = shared;
  if (loaded.state !== "ready") return <Waiting state={loaded.state} what="The settings" onRetry={reload} />;
  return <ChangedScreen data={loaded.data} onChanged={onChanged} onSignedOut={onSignedOut} />;
}

/** The theme, as three tiles: the Appearance section's own way of drawing appearance.theme. */
function Appearance({ theme, onTheme }: Props) {
  return (
    <section className="set-group" aria-labelledby="set-group-theme">
      <h3 className="sx-group-name" id="set-group-theme">
        Theme
      </h3>
      <div className="set-list set-tiles-card">
        <ThemeTiles choice={theme} onChoose={onTheme} />
      </div>
      <p className="set-group-note">{appearanceNote}</p>
    </section>
  );
}

/**
 * Light, Dark and System, each a small window drawn in that theme's tokens.
 * A choice is worn at once and kept, as the theme switch does (decision 0978).
 */
function ThemeTiles({ choice, onChoose }: { choice: ThemeChoice; onChoose: (c: ThemeChoice) => void }) {
  return (
    <div className="set-tiles" role="radiogroup" aria-label="Theme">
      {tilesFor(choice).map((t) => (
        <button
          key={t.value}
          type="button"
          role="radio"
          aria-checked={t.chosen}
          className={t.chosen ? "set-tile is-on" : "set-tile"}
          onClick={() => onChoose(t.value)}
        >
          <span className="set-tile-art">
            <TileArt theme={t.value} />
          </span>
          <span className="set-tile-label">{t.label}</span>
        </button>
      ))}
    </div>
  );
}

/** A window with two lines of text and a copper dot. System is split corner to corner. */
function TileArt({ theme }: { theme: Theme }) {
  const clip = useId();
  if (theme !== "system") {
    return (
      <svg viewBox="0 0 64 44" aria-hidden="true">
        <TileWindow theme={theme} />
      </svg>
    );
  }
  return (
    <svg viewBox="0 0 64 44" aria-hidden="true">
      <clipPath id={clip}>
        <path d="M64 0V44H0Z" />
      </clipPath>
      <TileWindow theme="light" />
      <g clipPath={`url(#${clip})`}>
        <TileWindow theme="dark" />
      </g>
    </svg>
  );
}

function TileWindow({ theme }: { theme: "light" | "dark" }) {
  return (
    <g className={`tile-${theme}`}>
      <rect className="tw-page" x="0.5" y="0.5" width="63" height="43" rx="6" />
      <rect className="tw-ink" x="9" y="12" width="28" height="4" rx="2" />
      <rect className="tw-muted" x="9" y="21" width="20" height="4" rx="2" />
      <circle className="tw-copper" cx="51" cy="32" r="4.5" />
    </g>
  );
}


/** What sits beside the sidebar, with room, before a section is chosen. */
function Pick() {
  return (
    <div className="set-pick">
      <p className="quiet">Choose a section, or search every setting. A change is kept as soon as you make it.</p>
    </div>
  );
}

// Profile

function ProfileScreen({ person, onSignedOut }: Props) {
  const [loaded, reload, put] = useLoaded<Profile>(readProfile, onSignedOut);
  const [text, setText] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<{ kind: "ok" | "err"; text: string } | null>(null);

  if (loaded.state !== "ready") {
    return (
      <Section title="About you">
        <Waiting state={loaded.state} what="Your profile" onRetry={reload} />
      </Section>
    );
  }
  const profile = loaded.data;
  const draft = text ?? profile.text;
  const count = [...draft].length;
  const over = count > profile.max_chars;

  async function save(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setNote(null);
    try {
      const kept = await writeProfile(draft);
      put(kept);
      setText(null);
      setNote({ kind: "ok", text: kept.text === "" ? "Cleared." : "Saved." });
    } catch (err) {
      if (err instanceof ApiError && err.kind === "signed-out") onSignedOut();
      else setNote({ kind: "err", text: said(err, "The profile could not be saved.") });
    } finally {
      setBusy(false);
    }
  }

  return (
    <Section
      title="About you"
      note="A few facts and preferences about you, in your own words."
        more={["Keystone puts this text at the start of every call to a model."]}
    >
      <form className="set-card set-stack" onSubmit={save}>
        <div className="field">
          <span className="field-label">Name</span>
          <span className="set-plain">{person.name}</span>
          <span className="set-hint">Your name was set when you were added to this install. It cannot be changed here yet.</span>
        </div>
        <label className="field">
          <span className="field-label">About you</span>
          <textarea
            className="input set-text"
            rows={8}
            value={draft}
            disabled={busy}
            placeholder="What you do, how you like answers written, anything you would otherwise repeat."
            onChange={(e) => {
              setText(e.target.value);
              setNote(null);
            }}
          />
        </label>
        <p className="set-hint">
          Your profile goes to every model you use, hosted ones too. Leave out anything that belongs in a sensitive space.
        </p>
        <div className="set-row">
          <button type="submit" className="button button-primary" disabled={busy || over || draft === profile.text}>
            Save
          </button>
          <span className={over ? "set-count is-over" : "set-count"}>
            {count} of {profile.max_chars} characters
          </span>
          {note && (
            <span className={note.kind === "ok" ? "set-ok" : "form-error"} role="status">
              {note.text}
            </span>
          )}
        </div>
      </form>
    </Section>
  );
}

// Models and keys

type Keys = { secrets: SecretName[]; registry: ModelRegistry };

async function readKeys(): Promise<Keys> {
  const [secrets, registry] = await Promise.all([listSecrets(), listModels()]);
  return { secrets, registry };
}

/** A button that asks once more before it acts. */
function Remove({ label, onRemove, disabled }: { label: string; onRemove: () => void; disabled?: boolean }) {
  const [asking, setAsking] = useState(false);
  if (!asking) {
    return (
      <button type="button" className="button set-small" disabled={disabled} onClick={() => setAsking(true)}>
        <Icon name="trash" size={16} />
        Remove
      </button>
    );
  }
  return (
    <span className="set-row">
      <button type="button" className="button button-danger set-small" disabled={disabled} onClick={onRemove}>
        {label}
      </button>
      <button type="button" className="button set-small" onClick={() => setAsking(false)}>
        Keep
      </button>
    </span>
  );
}

function ModelsAndKeys({ onSignedOut }: Props) {
  const [loaded, reload] = useLoaded<Keys>(readKeys, onSignedOut);
  const [error, setError] = useState("");
  const [editing, setEditing] = useState<RegisteredModel | "new" | "paste" | null>(null);

  if (loaded.state !== "ready") {
    return (
      <Section title="Models and keys">
        <Waiting state={loaded.state} what="Your models and keys" onRetry={reload} />
      </Section>
    );
  }
  const { secrets, registry } = loaded.data;

  // act runs one change and reads everything again, because a key and the
  // models that name it are shown together.
  async function act(change: () => Promise<void>, fallback: string): Promise<boolean> {
    setError("");
    try {
      await change();
      reload();
      return true;
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(said(e, fallback));
      return false;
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
        title="Keys"
        note="Each is stored encrypted on this machine and never shown again."
        more={["A key is kept under a name, and a model names the key it uses."]}
      >
        <div className="set-card">
          {secrets.length === 0 && <p className="quiet set-empty">No keys are stored.</p>}
          {secrets.map((s) => (
            <div key={s.name} className="set-item">
              <div className="set-item-main">
                <span className="set-mono">{s.name}</span>
                <span className="set-hint">{s.used_by.length > 0 ? `Used by ${s.used_by.join(", ")}` : "No model uses it"}</span>
              </div>
              <Remove label="Remove this key" onRemove={() => void act(() => deleteSecret(s.name), "The key could not be removed.")} />
            </div>
          ))}
        </div>
        <KeyForm providers={registry.providers ?? []} onSave={(name, value) => act(() => setSecret(name, value), "The key could not be stored.")} />
      </Section>

      <Section
        title="Models"
        note={`The models you can pick for a chat. You have ${registry.models.length} of the ${registry.max} a person may hold.`}
      >
        <div className="set-card">
          {registry.models.length === 0 && <p className="quiet set-empty">No models are set up. Add one below, and store its key above.</p>}
          {registry.models.map((m) => (
            <ModelRow
              key={m.entry.name}
              model={m}
              inProcess={registry.adapters.find((a) => a.name === m.entry.adapter)?.in_process ?? false}
              onEdit={() => setEditing(m)}
              onRemove={() => void act(() => removeModel(m.entry.name), "The model could not be removed.")}
            />
          ))}
        </div>
        {editing === null ? (
          <div className="set-row">
            <button type="button" className="button" onClick={() => setEditing("new")}>
              <Icon name="plus" size={16} />
              Add a model
            </button>
            <button type="button" className="button" onClick={() => setEditing("paste")}>
              Paste JSON
            </button>
          </div>
        ) : editing === "paste" ? (
          <ModelPaste
            taken={registry.models.map((m) => m.entry.name)}
            onSignedOut={onSignedOut}
            onCancel={() => setEditing(null)}
            onSaved={(whole) => {
              reload();
              if (whole) setEditing(null);
            }}
          />
        ) : (
          <ModelForm
            key={editing === "new" ? "new" : editing.entry.name}
            registry={registry}
            secrets={secrets}
            editing={editing === "new" ? null : editing}
            onCancel={() => setEditing(null)}
            onSave={async (entry, isNew) => {
              const done = await act(() => (isNew ? addModel(entry) : replaceModel(entry)), "The model could not be saved.");
              if (done) setEditing(null);
            }}
          />
        )}
      </Section>
    </>
  );
}

function KeyForm({ providers, onSave }: { providers: Provider[]; onSave: (name: string, value: string) => Promise<boolean> }) {
  // The provider picked: "" for none yet, or otherProvider for a name of the person's own.
  const [picked, setPicked] = useState(providers.length > 0 ? "" : otherProvider);
  const [name, setName] = useState("");
  const [value, setValue] = useState("");
  const [busy, setBusy] = useState(false);

  async function save(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    const done = await onSave(name.trim(), value);
    setBusy(false);
    // The value is dropped from the page whether or not it was stored.
    setValue("");
    if (done) {
      setName("");
      if (providers.length > 0) setPicked("");
    }
  }

  return (
    <form className="set-card set-stack" onSubmit={save}>
      <h3 className="set-subheading">Add a key</h3>
      <div className="set-grid">
        {providers.length > 0 && (
          <label className="field">
            <span className="field-label">Provider</span>
            <select
              className="input"
              value={picked}
              disabled={busy}
              onChange={(e) => {
                setPicked(e.target.value);
                setName(providers.find((p) => p.name === e.target.value)?.key ?? "");
              }}
            >
              <option value="">Choose a provider</option>
              {providers.map((p) => (
                <option key={p.name} value={p.name}>
                  {p.label}
                </option>
              ))}
              <option value={otherProvider}>Something else</option>
            </select>
            <span className="set-hint">{name !== "" && picked !== otherProvider ? `Kept as ${name}. A key already kept there is replaced.` : "Whose key it is."}</span>
          </label>
        )}
        {picked === otherProvider && (
          <label className="field">
            <span className="field-label">Name</span>
            <input
              className="input set-mono"
              value={name}
              disabled={busy}
              placeholder="provider.example"
              autoComplete="off"
              spellCheck={false}
              onChange={(e) => setName(e.target.value)}
            />
            <span className="set-hint">Lower-case letters, digits, dots, dashes and underscores. Storing under a name that is taken replaces the key.</span>
          </label>
        )}
        <label className="field">
          <span className="field-label">Key</span>
          <input
            className="input"
            type="password"
            value={value}
            disabled={busy}
            autoComplete="off"
            spellCheck={false}
            onChange={(e) => setValue(e.target.value)}
          />
          <span className="set-hint">Paste it here. It is sent once and cannot be read back.</span>
        </label>
      </div>
      <div>
        <button type="submit" className="button button-primary" disabled={busy || name.trim() === "" || value === ""}>
          Store the key
        </button>
      </div>
    </form>
  );
}

function ModelRow({ model, inProcess, onEdit, onRemove }: { model: RegisteredModel; inProcess: boolean; onEdit: () => void; onRemove: () => void }) {
  const e = model.entry;
  const [open, setOpen] = useState(false);
  const panel = useId();
  if (model.problem) {
    return (
      <div className="set-item">
        <div className="set-item-main">
          <span className="set-mono">{e.name}</span>
          <span className="form-error">{sentence(model.problem)}</span>
        </div>
        <Remove label="Remove this model" onRemove={onRemove} />
      </div>
    );
  }
  // The row is in plain words: the name the person gave it, where it runs and
  // what that means for what it is sent. The registry's own facts are behind
  // Details (decision 1016; the words are modelWords.ts's, with the tests).
  const tag = whereTag(e.class);
  const warning = keyWarning(model);
  return (
    <div className="set-model">
      <div className="set-item">
        <div className="set-item-main">
          <span className="set-model-name">
            <span className="set-item-title">{e.label}</span>
            <span className={tag.home ? "set-where is-home" : "set-where"}>{tag.word}</span>
          </span>
          <span className="set-hint">
            {whereSentence(e.class, inProcess)} {priceSentence(e.price)}
          </span>
          {warning && <span className="form-error">{warning}</span>}
        </div>
        <span className="set-row">
          <button type="button" className="set-details" aria-expanded={open} aria-controls={panel} onClick={() => setOpen(!open)}>
            Details
            <Icon name="caret" size={16} />
          </button>
          <button type="button" className="button set-small" onClick={onEdit}>
            <Icon name="pencil" size={16} />
            Edit
          </button>
          <Remove label="Remove this model" onRemove={onRemove} />
        </span>
      </div>
      {open && (
        <dl id={panel} className="set-facts">
          {modelDetails(model, levelName).map((d) => (
            <div key={d.label} className="set-fact">
              <dt>{d.label}</dt>
              <dd className={[d.mono ? "set-mono" : "", d.bad ? "is-bad" : ""].filter(Boolean).join(" ") || undefined}>{d.value}</dd>
            </div>
          ))}
        </dl>
      )}
    </div>
  );
}

const classNotes: Record<string, string> = {
  local: "Runs on this machine or the home network. It may read content from sensitive spaces.",
  hosted: "Someone else runs it. It never receives content from a sensitive space.",
  trusted: "Runs somewhere else, and you choose to trust it with content from sensitive spaces. Choose this with care.",
};

function ModelForm({
  registry,
  secrets,
  editing,
  onCancel,
  onSave,
}: {
  registry: ModelRegistry;
  secrets: SecretName[];
  editing: RegisteredModel | null;
  onCancel: () => void;
  onSave: (entry: ModelEntry, isNew: boolean) => Promise<void>;
}) {
  // An entry that is refused today has only its name, so it starts blank.
  const from = editing && !editing.problem ? editing.entry : null;
  const [name, setName] = useState(editing?.entry.name ?? "");
  const [label, setLabel] = useState(from?.label ?? "");
  const [adapter, setAdapter] = useState(from?.adapter ?? registry.adapters.find((a) => !a.in_process)?.name ?? "");
  const [endpoint, setEndpoint] = useState(from?.endpoint ?? "");
  const [providerModel, setProviderModel] = useState(from?.provider_model ?? "");
  const [cls, setCls] = useState(from?.class ?? "hosted");
  const [contextWindow, setContextWindow] = useState(from ? String(from.context_window) : "");
  const [outputLimit, setOutputLimit] = useState(from ? String(from.output_limit) : "");
  const [key, setKey] = useState(from?.key ?? "");
  const [caps, setCaps] = useState<string[]>(from?.capabilities ?? []);
  const [levels, setLevels] = useState<string[]>(from?.thinking_levels ?? []); // the thinking levels it takes (P10-17)
  const [priceIn, setPriceIn] = useState(from ? String(from.price.input) : "0");
  const [priceOut, setPriceOut] = useState(from ? String(from.price.output) : "0");
  const [busy, setBusy] = useState(false);

  const inProcess = registry.adapters.find((a) => a.name === adapter)?.in_process ?? false;
  // The provider is not kept: it is read from the adapter and the endpoint, so a changed one says so.
  const providers = registry.providers ?? [];
  const provider = providerOf(providers, adapter, endpoint);
  const speaks = registry.adapters.find((a) => a.name === adapter)?.speaks ?? "";

  async function save(e: FormEvent) {
    e.preventDefault();
    const entry: ModelEntry = {
      // Fields the form does not show, such as a certificate, are kept.
      ...(from ?? {}),
      name: name.trim(),
      label: label.trim(),
      adapter,
      class: inProcess ? "local" : cls,
      context_window: Number(contextWindow) || 0,
      output_limit: Number(outputLimit) || 0,
      capabilities: registry.capabilities.filter((c) => caps.includes(c)),
      price: { ...(from?.price ?? {}), input: Number(priceIn) || 0, output: Number(priceOut) || 0 },
      endpoint: inProcess ? undefined : endpoint.trim() || undefined,
      provider_model: inProcess ? undefined : providerModel.trim() || undefined,
      key: inProcess ? undefined : key.trim() || undefined,
      // Only a model that thinks lists levels; none listed is its adapter's default (P10-17).
      thinking_levels: caps.includes("thinking") && levels.length > 0 ? sortLevels(levels) : undefined,
    };
    if (inProcess) delete entry.ca_cert;
    setBusy(true);
    await onSave(entry, editing === null);
    setBusy(false);
  }

  return (
    <form className="set-card set-stack" onSubmit={save}>
      <h3 className="set-subheading">{editing ? `Edit ${editing.entry.name}` : "Add a model"}</h3>
      <div className="set-grid">
        {providers.length > 0 && (
          <label className="field set-wide">
            <span className="field-label">Provider</span>
            <select
              className="input"
              value={provider?.name ?? otherProvider}
              disabled={busy}
              onChange={(e) => {
                const p = providers.find((x) => x.name === e.target.value);
                setEndpoint(p?.endpoint ?? "");
                setKey(p?.key ?? "");
                if (!p) return;
                setAdapter(p.adapter);
                // Trusted is the person's own choice about a provider, so it is not undone here.
                if (cls === "local") setCls("hosted");
              }}
            >
              <option value={otherProvider}>Something else</option>
              {providers.map((p) => (
                <option key={p.name} value={p.name}>
                  {p.label}
                </option>
              ))}
            </select>
            <span className="set-hint">Fills in the adapter, the endpoint and the key's name. For a model on your own network, choose Something else.</span>
          </label>
        )}
        <label className="field">
          <span className="field-label">Name</span>
          <input
            className="input set-mono"
            value={name}
            disabled={busy || editing !== null}
            placeholder="example-large"
            autoComplete="off"
            spellCheck={false}
            onChange={(e) => setName(e.target.value)}
          />
          <span className="set-hint">
            {editing ? "A model is renamed by removing it and adding it again." : "Keystone's own name for it. Lower-case letters, digits, dots, dashes and underscores."}
          </span>
        </label>
        <label className="field">
          <span className="field-label">Label</span>
          <input className="input" value={label} disabled={busy} placeholder="Example Large" onChange={(e) => setLabel(e.target.value)} />
          <span className="set-hint">What the model picker shows.</span>
        </label>
        <label className="field">
          <span className="field-label">Adapter</span>
          <select className="input" value={adapter} disabled={busy} onChange={(e) => setAdapter(e.target.value)}>
            {registry.adapters.map((a) => (
              <option key={a.name} value={a.name}>
                {a.name}
              </option>
            ))}
          </select>
          <span className="set-hint">{speaks ? `Speaks ${speaks}.` : ""}</span>
        </label>
        <label className="field">
          <span className="field-label">Class</span>
          <select className="input" value={inProcess ? "local" : cls} disabled={busy || inProcess} onChange={(e) => setCls(e.target.value)}>
            {registry.classes.map((c) => (
              <option key={c} value={c}>
                {c}
              </option>
            ))}
          </select>
          <span className="set-hint">{classNotes[inProcess ? "local" : cls] ?? ""}</span>
        </label>
        {!inProcess && (
          <>
            <label className="field set-wide">
              <span className="field-label">Endpoint</span>
              <input
                className="input set-mono"
                value={endpoint}
                disabled={busy}
                placeholder="https://api.provider-one.example"
                autoComplete="off"
                spellCheck={false}
                onChange={(e) => setEndpoint(e.target.value)}
              />
              <span className="set-hint">The base address the adapter calls. Never put a key in it.</span>
            </label>
            <label className="field">
              <span className="field-label">Model name</span>
              <input
                className="input set-mono"
                value={providerModel}
                disabled={busy}
                placeholder="example-large-1"
                autoComplete="off"
                spellCheck={false}
                onChange={(e) => setProviderModel(e.target.value)}
              />
              <span className="set-hint">The provider's own name for the model.</span>
            </label>
            <label className="field">
              <span className="field-label">Key name</span>
              <input
                className="input set-mono"
                value={key}
                disabled={busy}
                list="set-key-names"
                placeholder="provider.example"
                autoComplete="off"
                spellCheck={false}
                onChange={(e) => setKey(e.target.value)}
              />
              <datalist id="set-key-names">
                {secrets.map((s) => (
                  <option key={s.name} value={s.name} />
                ))}
              </datalist>
              <span className="set-hint">The name of a stored key, never the key itself. Leave it empty when the endpoint asks for none.</span>
            </label>
          </>
        )}
        <label className="field">
          <span className="field-label">Context window</span>
          <input className="input" type="number" min={1} step={1} value={contextWindow} disabled={busy} placeholder="200000" onChange={(e) => setContextWindow(e.target.value)} />
          <span className="set-hint">The most tokens one call may hold, input and output together.</span>
        </label>
        <label className="field">
          <span className="field-label">Output limit</span>
          <input className="input" type="number" min={1} step={1} value={outputLimit} disabled={busy} placeholder="16000" onChange={(e) => setOutputLimit(e.target.value)} />
          <span className="set-hint">The most tokens the model writes in one reply.</span>
        </label>
        <label className="field">
          <span className="field-label">Price in, dollars for a million tokens</span>
          <input className="input" type="number" min={0} step="any" value={priceIn} disabled={busy} onChange={(e) => setPriceIn(e.target.value)} />
        </label>
        <label className="field">
          <span className="field-label">Price out, dollars for a million tokens</span>
          <input className="input" type="number" min={0} step="any" value={priceOut} disabled={busy} onChange={(e) => setPriceOut(e.target.value)} />
        </label>
        <fieldset className="set-fieldset set-wide">
          <legend className="field-label">What it can do</legend>
          <div className="set-checks set-checks-noted">
            {registry.capabilities.map((c) => (
              <label key={c} className="set-check">
                <input
                  type="checkbox"
                  checked={caps.includes(c)}
                  disabled={busy}
                  onChange={(e) => setCaps(tickAbility(caps, c, e.target.checked))}
                />
                <span>
                  {c}
                  {abilityNotes[c] && <span className="set-hint set-check-note">{abilityNotes[c]}</span>}
                </span>
              </label>
            ))}
          </div>
          <span className="set-hint">A chat model can have any of tools, vision, files and thinking. Embedding and decision each stand alone, so ticking one clears the rest.</span>
        </fieldset>
        {caps.includes("thinking") && (
          // P10-17: the levels a person may pick for it in a chat. None ticked is its adapter's default.
          <fieldset className="set-fieldset set-wide">
            <legend className="field-label">Thinking levels it takes</legend>
            <div className="set-checks">
              {(registry.thinking_levels ?? levelOrder).map((l) => (
                <label key={l} className="set-check">
                  <input type="checkbox" checked={levels.includes(l)} disabled={busy} onChange={(e) => setLevels(e.target.checked ? [...levels, l] : levels.filter((x) => x !== l))} />
                  {levelName(l)}
                </label>
              ))}
            </div>
            <span className="set-hint">The levels you can pick in a chat. Leave all unticked for its adapter's default. Chat Completions has none, so tick its own.</span>
          </fieldset>
        )}
      </div>
      <div className="set-row">
        <button type="submit" className="button button-primary" disabled={busy || name.trim() === "" || label.trim() === ""}>
          {editing ? "Save the model" : "Add the model"}
        </button>
        <button type="button" className="button" disabled={busy} onClick={onCancel}>
          Cancel
        </button>
      </div>
    </form>
  );
}
