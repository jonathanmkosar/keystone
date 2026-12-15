import { useEffect, useState, type FormEvent } from "react";
import { ApiError, listPeople, signIn, type Person } from "./api";
import { firstName } from "./composerSheet";
import { Icon, type IconName } from "./Icon";
import { Arch } from "./Mark";
import { initials, nextTheme, passwordLabel, themeButtonHint, themeButtonText } from "./signInPage";
import type { ThemeChoice } from "./theme";
import "./signin-page.css";

// Keystone's own sign-in page, shown only when Cloudflare is not in front,
// from the owner's canvas board of that name (decision 1016): the large arch
// standing on the card, the wordmark inside it with a double copper rule
// under it, the people as rows with a round of their initials and a copper
// tick on the chosen one, and one quiet theme button under the card. The
// same card says the server is not ready, and that no one has been added.
// The words that are worked out are in signInPage.ts, with the tests.

type People = { state: "loading" } | { state: "ready"; people: Person[] } | { state: "not-ready"; status: number };

const themeIcons: Record<ThemeChoice, IconName> = { dark: "moon", light: "sun", system: "system" };

/** The arch, the card under it with the wordmark, and the theme button under the card. The admin's sign-in stands in it too (AdminApp.tsx). */
export function Card({ theme, onTheme, children }: { theme: ThemeChoice; onTheme: (c: ThemeChoice) => void; children: React.ReactNode }) {
  return (
    <div className="center-page si-page">
      <div className="si-stack">
        <div className="si-arch">
          <Arch />
        </div>
        <div className="si-card">
          <div className="si-wordmark">Keystone</div>
          {children}
        </div>
      </div>
      {/* One button in place of the three-way switch: it says the theme that
          is on, and each press wears the next of dark, light and system. */}
      <button type="button" className="si-theme" aria-label={themeButtonHint(theme)} title={themeButtonHint(theme)} onClick={() => onTheme(nextTheme(theme))}>
        <Icon name={themeIcons[theme]} size={16} />
        {themeButtonText(theme)}
      </button>
    </div>
  );
}

/** Shown while the server is checked, and when it does not answer. */
export function NotReady({
  status,
  theme,
  onTheme,
  onRetry,
}: {
  status: number;
  theme: ThemeChoice;
  onTheme: (c: ThemeChoice) => void;
  onRetry: () => void;
}) {
  return (
    <Card theme={theme} onTheme={onTheme}>
      <h1 className="si-title">The server is not ready</h1>
      <p className="quiet">
        The page loaded, but Keystone did not answer the interface's calls
        {status ? ` (${status})` : ""}. Start it with keystone serve, or wait for the server to finish starting.
      </p>
      <button type="button" className="button button-primary si-submit" onClick={onRetry}>
        <Icon name="retry" size={16} />
        Try again
      </button>
    </Card>
  );
}

/** Lists the people on the install. The person picks their own and types a password. */
export function SignIn({
  theme,
  onTheme,
  onSignedIn,
  onNotReady,
}: {
  theme: ThemeChoice;
  onTheme: (c: ThemeChoice) => void;
  onSignedIn: (p: Person) => void;
  onNotReady: (status: number) => void;
}) {
  const [people, setPeople] = useState<People>({ state: "loading" });
  const [chosen, setChosen] = useState<string>("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");

  async function load() {
    setPeople({ state: "loading" });
    try {
      const list = await listPeople();
      setPeople({ state: "ready", people: list });
      if (list.length === 1) setChosen(list[0].id);
    } catch (e) {
      setPeople({ state: "not-ready", status: e instanceof ApiError ? e.status : 0 });
    }
  }

  useEffect(() => {
    void load();
  }, []);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!chosen || !password || busy) return;
    setBusy(true);
    setMessage("");
    try {
      onSignedIn(await signIn(chosen, password));
    } catch (err) {
      if (err instanceof ApiError && err.kind === "refused") setMessage("That password is not right.");
      else if (err instanceof ApiError && err.kind === "wait")
        setMessage("Too many wrong passwords. Wait a minute, then try again.");
      else if (err instanceof ApiError && err.kind === "not-ready") onNotReady(err.status);
      else if (err instanceof ApiError && err.code === "disabled") setMessage("This account is disabled. Ask the admin to enable it.");
      else setMessage("Sign-in did not work. Try again.");
      setPassword("");
    } finally {
      setBusy(false);
    }
  }

  if (people.state === "loading") {
    return (
      <Card theme={theme} onTheme={onTheme}>
        <p className="quiet" aria-busy="true">
          Loading.
        </p>
      </Card>
    );
  }
  if (people.state === "not-ready") {
    return <NotReady status={people.status} theme={theme} onTheme={onTheme} onRetry={load} />;
  }
  if (people.people.length === 0) {
    return (
      <Card theme={theme} onTheme={onTheme}>
        <h1 className="si-title">No one has been added yet</h1>
        <p className="quiet">
          This install has no people. Add one with go run ./tools/tenant, give them a password, then try again.
        </p>
        <button type="button" className="button button-primary si-submit" onClick={load}>
          <Icon name="retry" size={16} />
          Try again
        </button>
      </Card>
    );
  }

  const person = people.people.find((p) => p.id === chosen);
  return (
    <Card theme={theme} onTheme={onTheme}>
      <form className="si-form" onSubmit={submit}>
        <div className="si-who-part">
          <h1 className="si-title">Sign in</h1>
          <div className="si-people" role="radiogroup" aria-label="Who is signing in">
            {people.people.map((p) => {
              const on = chosen === p.id;
              return (
                <button
                  key={p.id}
                  type="button"
                  role="radio"
                  aria-checked={on}
                  className={on ? "si-who is-on" : "si-who"}
                  onClick={() => {
                    setChosen(p.id);
                    setMessage("");
                  }}
                >
                  <span className="si-avatar" aria-hidden="true">
                    {initials(p.name)}
                  </span>
                  <span className="si-who-name">{p.name}</span>
                  {on && (
                    <span className="si-tick" aria-hidden="true">
                      <Icon name="check" size={20} />
                    </span>
                  )}
                </button>
              );
            })}
          </div>
        </div>
        <label className="si-field">
          <span className="si-label">{passwordLabel(person ? firstName(person.name) : "")}</span>
          <input
            className="input si-input"
            type="password"
            autoComplete="current-password"
            value={password}
            disabled={!chosen}
            onChange={(e) => setPassword(e.target.value)}
          />
        </label>
        {message && (
          <p className="form-error" role="alert">
            {message}
          </p>
        )}
        <button type="submit" className="button button-primary si-submit" disabled={!chosen || !password || busy}>
          {busy ? "Signing in" : "Sign in"}
        </button>
      </form>
    </Card>
  );
}
