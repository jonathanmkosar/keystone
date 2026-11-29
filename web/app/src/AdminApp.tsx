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
import { Icon } from "./Icon";
import { Mark } from "./Mark";
import { ThemeSwitch } from "./ThemeSwitch";
import { useTheme } from "./theme";

/** Whether a page path is the admin account's, drawn by AdminApp in place of the person's app. */
export function isAdminPath(path: string): boolean {
  return path === "/admin" || path.startsWith("/admin/");
}

type State = { kind: "loading" } | { kind: "signed-out" } | { kind: "signed-in"; session: AdminSession } | { kind: "not-ready"; status: number };

function go(path: string) {
  if (window.location.pathname !== path) window.history.replaceState(null, "", path);
}

function Card({ children }: { children: React.ReactNode }) {
  return (
    <div className="center-page">
      <div className="center-card">
        <div className="brand brand-center">
          <Mark size={40} />
          <span className="wordmark wordmark-large">Keystone</span>
        </div>
        {children}
      </div>
    </div>
  );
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
      if (!isAdminSettingsPath(window.location.pathname) && !isAdminConnectorsPath(window.location.pathname) && !isAdminSearchPath(window.location.pathname)) go("/admin");
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") {
        setState({ kind: "signed-out" });
        go("/admin/sign-in");
      } else setState({ kind: "not-ready", status: e instanceof ApiError ? e.status : 0 });
    }
  }

  useEffect(() => {
    void check();
  }, []);

  if (state.kind === "loading") {
    return (
      <Card>
        <p className="quiet" aria-busy="true">
          Loading.
        </p>
      </Card>
    );
  }
  if (state.kind === "not-ready") {
    return (
      <Card>
        <h1 className="card-title">The server is not ready</h1>
        <p className="quiet">Keystone did not answer{state.status ? ` (${state.status})` : ""}. Start it with keystone serve, then try again.</p>
        <button type="button" className="button button-primary" onClick={() => void check()}>
          <Icon name="retry" size={16} />
          Try again
        </button>
        <ThemeSwitch choice={theme} onChoose={setTheme} />
      </Card>
    );
  }
  if (state.kind === "signed-out") {
    return (
      <AdminSignIn
        onSignedIn={(session) => {
          setState({ kind: "signed-in", session });
          go("/admin");
        }}
        footer={<ThemeSwitch choice={theme} onChoose={setTheme} />}
      />
    );
  }

  const { account, session } = state.session;
  // The settings screens (P15-03) are drawn for their own paths.
  if (isAdminSettingsPath(window.location.pathname)) return <AdminSettingsPage path={window.location.pathname} onSignedOut={() => void check()} />;
  if (isAdminConnectorsPath(window.location.pathname)) return <AdminConnectorsPage path={window.location.pathname} onSignedOut={() => void check()} />;
  if (isAdminSearchPath(window.location.pathname)) return <AdminWebSearchPage path={window.location.pathname} onSignedOut={() => void check()} />;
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
      </p>
      <AdminSections />
    </div>
  );
}

/** /admin/sign-in: the admin account's name and its password. */
function AdminSignIn({ onSignedIn, footer }: { onSignedIn: (s: AdminSession) => void; footer: React.ReactNode }) {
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
    <Card>
      <h1 className="card-title">Admin sign-in</h1>
      <p className="quiet">The admin account is separate from your own. An account is made on the server with go run ./tools/admin.</p>
      <form className="signin-form" onSubmit={submit}>
        <label className="field">
          <span className="field-label">Admin account</span>
          <input className="input" autoComplete="username" value={account} onChange={(e) => setAccount(e.target.value)} />
        </label>
        <label className="field">
          <span className="field-label">Password</span>
          <input className="input" type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} />
        </label>
        {message && (
          <p className="form-error" role="alert">
            {message}
          </p>
        )}
        <button type="submit" className="button button-primary" disabled={!account.trim() || !password || busy}>
          {busy ? "Signing in" : "Sign in"}
        </button>
      </form>
      {footer}
    </Card>
  );
}
