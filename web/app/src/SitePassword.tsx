// Signed-in sites (P10-10): one site's saved password, under its row: the
// password line, Sign in by itself or Ask first, Change password (a form
// with the page's own inputs, so a password manager fills it) and Remove
// password. No route gives a password back: Change password asks for both
// values again. Built from the tokens as the rows of the General screen,
// with no mockup: provisional on the agent mockups (P1-05).

import { useId, useState, type FormEvent } from "react";
import { ApiError } from "./api";
import { removePassword, savePassword, setSignInHow } from "./signInCardCalls";
import { passwordLine } from "./signInCardWords";
import type { Site } from "./signInWords";
import { said } from "./SettingsParts";
import "./signin-cards.css";

const words = {
  selfLabel: "Sign in by itself",
  selfLine: "Off, the agent asks you first each time it signs in.",
  change: "Change password",
  save: "Save a password",
  remove: "Remove password",
  removeAsk: (domain: string) => `Remove the password saved for ${domain}? The agent will ask for it in the chat next time.`,
  username: "User name or email",
  password: "Password",
  saveButton: "Save",
  cancel: "Cancel",
};

export function SitePassword({ site, busy, onChanged, onSignedOut }: { site: Site; busy: boolean; onChanged: (s: Site, note: string) => void; onSignedOut: () => void }) {
  const id = useId();
  const [editing, setEditing] = useState(false);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [working, setWorking] = useState(false);
  const [problem, setProblem] = useState("");

  async function run(what: () => Promise<Site>, note: string, failed: string): Promise<boolean> {
    setWorking(true);
    setProblem("");
    try {
      onChanged(await what(), note);
      return true;
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setProblem(said(e, failed));
      return false;
    } finally {
      setWorking(false);
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (username.trim() === "" || password === "") {
      setProblem("Type the user name and the password.");
      return;
    }
    const ok = await run(() => savePassword(site.id, username.trim(), password), `The password for ${site.domain} is saved.`, "The password could not be saved.");
    if (ok) {
      setPassword("");
      setUsername("");
      setEditing(false);
    }
  }

  const off = busy || working;
  return (
    <div className="sis-password">
      <span className="sis-line">{passwordLine(site)}</span>
      <span className="sis-acts">
        {site.password && (
          <label className="sis-sensitive" title={words.selfLine}>
            <input
              type="checkbox"
              checked={site.signin !== "ask"}
              disabled={off}
              onChange={(e) => void run(() => setSignInHow(site.id, e.target.checked ? "self" : "ask"), "", "The site could not be changed.")}
            />
            {words.selfLabel}
          </label>
        )}
        <button type="button" className="button sis-button" disabled={off} aria-expanded={editing} onClick={() => setEditing((v) => !v)}>
          {site.password ? words.change : words.save}
        </button>
        {site.password && (
          <button
            type="button"
            className="sg-act sis-forget"
            disabled={off}
            onClick={() => {
              if (!window.confirm(words.removeAsk(site.domain))) return;
              void run(() => removePassword(site.id), `The password for ${site.domain} is removed.`, "The password could not be removed.");
            }}
          >
            {words.remove}
          </button>
        )}
      </span>
      {editing && (
        <form className="sic-form sis-password-form" method="post" action="#" onSubmit={(e) => void submit(e)}>
          <label className="sic-label" htmlFor={`${id}-user`}>
            {words.username}
          </label>
          <input id={`${id}-user`} className="input sic-input" type="text" name="username" autoComplete="username" autoCapitalize="off" autoCorrect="off" spellCheck={false} value={username} disabled={off} onChange={(e) => setUsername(e.target.value)} />
          <label className="sic-label" htmlFor={`${id}-pass`}>
            {words.password}
          </label>
          <input id={`${id}-pass`} className="input sic-input" type="password" name="password" autoComplete="current-password" value={password} disabled={off} onChange={(e) => setPassword(e.target.value)} />
          <span className="sis-acts">
            <button type="submit" className="button button-primary" disabled={off}>
              {words.saveButton}
            </button>
            <button
              type="button"
              className="button"
              disabled={off}
              onClick={() => {
                setEditing(false);
                setPassword("");
                setProblem("");
              }}
            >
              {words.cancel}
            </button>
          </span>
        </form>
      )}
      {problem && (
        <p className="form-error sg-error" role="alert">
          {problem}
        </p>
      )}
    </div>
  );
}
