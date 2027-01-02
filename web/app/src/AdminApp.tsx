// The admin account's pages (P15-01): /admin/sign-in, and /admin, which
// shows only admin controls. An admin is a separate account: it has no
// chats, no files and no models, and signs in apart from any person. The
// screens for people and the install are P15-02's (AdminPeople.tsx); admin
// settings come with P15-03.
// docs/architecture/admin.md.

import { useEffect, useState, type FormEvent } from "react";
import { ApiError } from "./api";
import { adminSignIn, adminSignOut, adminWho, type AdminSession } from "./adminCalls";
import { AdminSections } from "./AdminPeople";
// Settings from the browser (P15-03): the install's settings and a person's tenant-admin settings.
import { AdminSettingsPage, isAdminSettingsPath } from "./AdminSettings";
// The admin's connectors, for everyone or one person (P7-10).
import { AdminConnectorsPage, isAdminConnectorsPath } from "./AdminConnectors";
// The admin's web search providers, for everyone or one person (P7-08).
import { AdminWebSearchPage, isAdminSearchPath } from "./AdminWebSearch";
// The Google client everyone connects with (decision 1106).
import { AdminGooglePage, isAdminGooglePath } from "./AdminGoogle";
// Waymarks, offered to everyone (decision 1131).
import { AdminWaymarksPage, isAdminWaymarksPath } from "./AdminWaymarks";
// Nightly backups (P13-06).
import { AdminBackupsPage, isAdminBackupsPath } from "./AdminBackups";
// Views and view sets (P15-04).
import { AdminViewsPage, isAdminViewsPath } from "./AdminViews";
import { Icon } from "./Icon";
import { Mark } from "./Mark";
import { ThemeSwitch } from "./ThemeSwitch";
import { useTheme, type ThemeChoice } from "./theme";
import { Card } from "./SignIn";

/** Whether a page path is the admin account's, drawn by AdminApp in place of the person's app. */
export function isAdminPath(path: string): boolean {
  return path === "/admin" || path.startsWith("/admin/");
}

// person: the server refused with a 403, which is its answer to someone
// signed in as a person and not as an admin. They are shown the admin's
// sign-in, with a line that says why.
type State = { kind: "loading" } | { kind: "signed-out"; person: boolean } | { kind: "signed-in"; session: AdminSession } | { kind: "not-ready"; status: number };

function go(path: string) {
  if (window.location.pathname !== path) window.history.replaceState(null, "", path);
}


function when(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString();
}

export function AdminApp() {
  const [state, setState] = useState<State>({ kind: "loading" });
  const [theme, setTheme] = useTheme();

  async function check() {
    setState({ kind: "loading" });
    try {
      const session = await adminWho();
      setState({ kind: "signed-in", session });
      if (!isAdminSettingsPath(window.location.pathname) && !isAdminConnectorsPath(window.location.pathname) && !isAdminSearchPath(window.location.pathname) && !isAdminGooglePath(window.location.pathname) && !isAdminWaymarksPath(window.location.pathname) && !isAdminBackupsPath(window.location.pathname) && !isAdminViewsPath(window.location.pathname)) go("/admin");
    } catch (e) {
      const person = e instanceof ApiError && e.status === 403;
      if (person || (e instanceof ApiError && e.kind === "signed-out")) {
        setState({ kind: "signed-out", person });
        go("/admin/sign-in");
      } else setState({ kind: "not-ready", status: e instanceof ApiError ? e.status : 0 });
    }
  }

  useEffect(() => {
    void check();
  }, []);

  if (state.kind === "loading") {
    return (
      <Card theme={theme} onTheme={setTheme}>
        <p className="quiet" aria-busy="true">
          Loading.
        </p>
      </Card>
    );
  }
  if (state.kind === "not-ready") {
    return (
      <Card theme={theme} onTheme={setTheme}>
        <h1 className="si-title">The server is not ready</h1>
        <p className="quiet">Keystone did not answer{state.status ? ` (${state.status})` : ""}. Start it with keystone serve, then try again.</p>
        <button type="button" className="button button-primary si-submit" onClick={() => void check()}>
          <Icon name="retry" size={16} />
          Try again
        </button>
      </Card>
    );
  }
  if (state.kind === "signed-out") {
    return (
      <AdminSignIn
        person={state.person}
        theme={theme}
        onTheme={setTheme}
        onSignedIn={(session) => {
          setState({ kind: "signed-in", session });
          go("/admin");
        }}
      />
    );
  }

  const { account, session } = state.session;
  // The settings screens (P15-03) are drawn for their own paths.
  if (isAdminSettingsPath(window.location.pathname)) return <AdminSettingsPage path={window.location.pathname} onSignedOut={() => void check()} />;
  if (isAdminConnectorsPath(window.location.pathname)) return <AdminConnectorsPage path={window.location.pathname} onSignedOut={() => void check()} />;
  if (isAdminSearchPath(window.location.pathname)) return <AdminWebSearchPage path={window.location.pathname} onSignedOut={() => void check()} />;
  if (isAdminBackupsPath(window.location.pathname)) return <AdminBackupsPage onSignedOut={() => void check()} />;
  if (isAdminGooglePath(window.location.pathname)) return <AdminGooglePage onSignedOut={() => void check()} />;
  if (isAdminWaymarksPath(window.location.pathname)) return <AdminWaymarksPage onSignedOut={() => void check()} />;
  if (isAdminViewsPath(window.location.pathname)) return <AdminViewsPage path={window.location.pathname} onSignedOut={() => void check()} />;
  async function leave() {
    try {
      await adminSignOut();
    } catch {
      // Whatever the server said, ask it again who is signed in.
    }
    await check();
  }
  // People, A person and Install (P15-02), under who is signed in.
  return (
    <div className="adm-page">
      <div className="adm-top">
        <div className="brand">
          <Mark size={26} />
          <span className="wordmark">Keystone</span>
        </div>
        <p className="quiet adm-who">
          Signed in as <strong>{account.name}</strong>, an admin account, until {when(session.expires)} or {when(session.idle_until)} if left unused.
        </p>
        <div className="adm-actions">
          <ThemeSwitch choice={theme} onChoose={setTheme} />
          <button type="button" className="button" onClick={() => void leave()}>
            Sign out
          </button>
        </div>
      </div>
      <p className="quiet adm-links">
        <a href="/admin/settings">Settings for the whole install</a>, and each person's own settings from their page (P15-03).
        {" "}
        <a href="/admin/connectors">Connectors</a> for everyone, and for one person from their page (P7-10).
        {" "}
        <a href="/admin/web-search">Web search providers</a> for everyone, and for one person from their page (P7-08).
        {" "}
        <a href="/admin/google">Google</a>, the client everyone connects Gmail and Calendar with.
        {" "}
        <a href="/admin/waymarks">Waymarks</a>, a wiki of their own for each person who wants one.
        {" "}
        <a href="/admin/backups">Backups</a>, made of everyone each night.
        {" "}
        <a href="/admin/view-sets">View sets</a>, which say what each person has, chosen for one person on their page (P15-04).
      </p>
      <AdminSections />
    </div>
  );
}

/** /admin/sign-in: the admin account's name and its password, in the frame of the person's sign-in (SignIn.tsx). */
function AdminSignIn({ person, theme, onTheme, onSignedIn }: { person: boolean; theme: ThemeChoice; onTheme: (c: ThemeChoice) => void; onSignedIn: (s: AdminSession) => void }) {
  const [account, setAccount] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!account.trim() || !password || busy) return;
    setBusy(true);
    setMessage("");
    try {
      onSignedIn(await adminSignIn(account.trim(), password));
    } catch (err) {
      if (err instanceof ApiError && err.kind === "refused") setMessage("That account name or password is not right.");
      else if (err instanceof ApiError && err.kind === "wait") setMessage("Too many wrong passwords. Wait a minute, then try again.");
      else setMessage("Sign-in did not work. Check that the server is running, then try again.");
      setPassword("");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card theme={theme} onTheme={onTheme}>
      <h1 className="si-title">Admin sign-in</h1>
      <p className="quiet">
        {person
          ? "You are signed in as yourself, and these pages are for the admin account. It signs in separately, here."
          : "The admin account is separate from your own, and signs in here."}
      </p>
      <form className="si-form" onSubmit={submit}>
        <label className="si-field">
          <span className="si-label">Admin account</span>
          <input className="input si-input" autoComplete="username" value={account} onChange={(e) => setAccount(e.target.value)} />
        </label>
        <label className="si-field">
          <span className="si-label">Password</span>
          <input className="input si-input" type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} />
        </label>
        {message && (
          <p className="form-error" role="alert">
            {message}
          </p>
        )}
        <button type="submit" className="button button-primary si-submit" disabled={!account.trim() || !password || busy}>
          {busy ? "Signing in" : "Sign in"}
        </button>
      </form>
      <details className="for-admin">
        <summary>For the admin</summary>
        <p>An admin account is made on the server, with go run ./tools/admin.</p>
      </details>
    </Card>
  );
}
