// Settings, Profile, Password and devices (P2-07): the person's own
// password, and every place they are signed in, with a way to sign one out
// or all the others. docs/architecture/signin.md.

import { useState, type FormEvent } from "react";
import { ApiError } from "./api";
import { changePassword, endOtherSessions, endSession, readAccount, type Account, type DeviceSession } from "./accountCalls";
import { changedWords, deviceLine, deviceName, passwordProblem } from "./accountWords";
import { said, Section, useLoaded, Waiting } from "./SettingsParts";
import { ago } from "./sideMenuRules";

type Props = { onSignedOut: () => void };

const day = (iso: string) => new Date(iso).toLocaleDateString(undefined, { month: "short", day: "numeric" });

export function AccountSettings({ onSignedOut }: Props) {
  const [loaded, reload] = useLoaded<Account>(readAccount, onSignedOut);
  if (loaded.state !== "ready") {
    return (
      <Section title="Password and devices">
        <Waiting state={loaded.state} what="Your account" onRetry={reload} />
      </Section>
    );
  }
  return (
    <>
      <PasswordForm account={loaded.data} onSignedOut={onSignedOut} onChanged={reload} />
      <Devices sessions={loaded.data.sessions} onSignedOut={onSignedOut} onChanged={reload} />
    </>
  );
}

function PasswordForm({ account, onSignedOut, onChanged }: Props & { account: Account; onChanged: () => void }) {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [again, setAgain] = useState("");
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<{ ok: boolean; text: string } | null>(null);

  async function save(e: FormEvent) {
    e.preventDefault();
    const problem = passwordProblem(next, again, account.password_min_length);
    if (problem) {
      setNote({ ok: false, text: problem });
      return;
    }
    setBusy(true);
    setNote(null);
    try {
      const ended = await changePassword(current, next);
      setCurrent("");
      setNext("");
      setAgain("");
      setNote({ ok: true, text: changedWords(ended) });
      onChanged();
    } catch (err) {
      if (err instanceof ApiError && err.kind === "signed-out") onSignedOut();
      else setNote({ ok: false, text: said(err, "The password could not be changed.") });
    } finally {
      setBusy(false);
    }
  }

  const field = (label: string, value: string, set: (v: string) => void, kind: "current-password" | "new-password") => (
    <label className="field">
      <span className="field-label">{label}</span>
      <input
        className="input"
        type="password"
        autoComplete={kind}
        value={value}
        disabled={busy}
        onChange={(e) => {
          set(e.target.value);
          setNote(null);
        }}
      />
    </label>
  );

  return (
    <Section
      title="Password"
      note={account.has_password ? "Changing it signs out your other devices." : "You have none yet. You sign in another way."}
      more={[`${account.password_min_length} characters or more, and anything else is up to you.`, "This device stays signed in."]}
    >
      <form className="set-card set-stack" onSubmit={(e) => void save(e)}>
        {account.has_password && field("Password now", current, setCurrent, "current-password")}
        {field("New password", next, setNext, "new-password")}
        {field("New password again", again, setAgain, "new-password")}
        <div className="set-row">
          <button type="submit" className="button button-primary" disabled={busy || next === "" || again === "" || (account.has_password && current === "")}>
            {account.has_password ? "Change password" : "Set password"}
          </button>
          {note && (
            <span className={note.ok ? "set-ok" : "form-error"} role="status">
              {note.text}
            </span>
          )}
        </div>
      </form>
    </Section>
  );
}

function Devices({ sessions, onSignedOut, onChanged }: Props & { sessions: DeviceSession[]; onChanged: () => void }) {
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const others = sessions.filter((s) => !s.current).length;

  async function run(id: string, act: () => Promise<unknown>) {
    setBusy(id);
    setError("");
    try {
      await act();
      onChanged();
    } catch (err) {
      if (err instanceof ApiError && err.kind === "signed-out") onSignedOut();
      else setError(said(err, "It could not be signed out."));
    } finally {
      setBusy("");
    }
  }

  return (
    <Section title="Signed-in devices" note="Sign out any you do not know." more={["A phone that is signed out takes no more notices.", "If you do not know one, change your password too."]}>
      <div className="set-card">
        {sessions.map((s) => (
          <div className="set-item" key={s.id} data-session={s.current ? "current" : "other"}>
            <div className="set-item-main">
              <span className="set-item-title">{deviceName(s)}</span>
              <span className="set-hint">{deviceLine(s, ago, day)}</span>
            </div>
            {!s.current && (
              <button type="button" className="button set-small" disabled={busy !== ""} aria-label={`Sign out ${deviceName(s)}`} onClick={() => void run(s.id, () => endSession(s.id))}>
                {busy === s.id ? "Signing out" : "Sign out"}
              </button>
            )}
          </div>
        ))}
      </div>
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      {others > 1 && (
        <div>
          <button type="button" className="button" disabled={busy !== ""} onClick={() => void run("all", endOtherSessions)}>
            Sign out all other devices
          </button>
        </div>
      )}
    </Section>
  );
}
