// Backups, on the admin's pages (P13-06, decision 1130): where a backup of
// everyone goes each night, the key it is sealed to, and how the last one
// went. The half of the key that opens them is shown once, here.
// docs/architecture/backup.md.

import { useEffect, useRef, useState, type FormEvent } from "react";
import { ApiError, call } from "./api";
import { backupsFrom, howItStands, inTheFolder, type Backups } from "./backupWords";
import { Icon } from "./Icon";
import { Brief } from "./Info";
import { Mark } from "./Mark";
import { CopyButton } from "./Markdown";
import "./admin-settings.css";
import "./admin-connectors.css";

const route = "/api/v1/admin/backups";

/** Whether a page path is the admin's Backups page. */
export function isAdminBackupsPath(path: string): boolean {
  return path === "/admin/backups";
}

function sentence(e: unknown, fallback: string): string {
  if (!(e instanceof ApiError) || !e.said) return fallback;
  return e.said.charAt(0).toUpperCase() + e.said.slice(1).replace(/\.$/, "") + ".";
}

export function AdminBackupsPage({ onSignedOut }: { onSignedOut: () => void }) {
  const [now, setNow] = useState<Backups | null>(null);
  const [folder, setFolder] = useState("");
  const [at, setAt] = useState("");
  const [keep, setKeep] = useState("");
  const [secret, setSecret] = useState("");
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const signedOut = useRef(onSignedOut);
  signedOut.current = onSignedOut;

  function fill(b: Backups) {
    setNow(b);
    setFolder(b.folder);
    setAt(b.at);
    setKeep(String(b.keep));
  }

  async function run(f: () => Promise<void>, fallback: string) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await f();
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") signedOut.current();
      else setError(sentence(e, fallback));
    } finally {
      setBusy(false);
    }
  }

  useEffect(() => {
    void run(async () => fill(backupsFrom(await call("GET", route))), "Backups could not be read.");
    // Read once, when the page opens.
  }, []);

  // The first is made by itself within a minute of the folder and the key.
  const running = now?.running === true || (now?.on === true && !now.made && !now.problem);
  useEffect(() => {
    if (!running) return;
    const timer = window.setInterval(() => {
      call("GET", route)
        .then((d) => setNow(backupsFrom(d)))
        .catch(() => undefined); // the next look says
    }, 2000);
    return () => window.clearInterval(timer);
  }, [running]);

  function save(e: FormEvent) {
    e.preventDefault();
    void run(async () => {
      fill(backupsFrom(await call("PUT", route, { folder: folder.trim(), at: at.trim(), keep: Number(keep) || 0 })));
      setNotice("Saved.");
    }, "That could not be saved.");
  }

  function makeKey() {
    void run(async () => {
      const got = (await call("POST", route + "/key")) as { private_key?: unknown; backups?: unknown };
      if (typeof got.private_key !== "string") throw new ApiError("not-ready", 200);
      setSecret(got.private_key);
      setAsking(false);
      setNow(backupsFrom(got.backups));
    }, "The key could not be made.");
  }

  const changed = now !== null && (folder.trim() !== now.folder || at.trim() !== now.at || keep !== String(now.keep));

  return (
    <div className="as-page">
      <header className="as-head">
        <div className="brand">
          <Mark size={28} />
          <span className="wordmark">Keystone</span>
        </div>
        <h1 className="as-title">Admin</h1>
        <nav className="set-tabs" aria-label="Admin sections">
          <a className="set-tab" href="/admin">
            Overview
          </a>
          <a className="set-tab" href="/admin/connectors">
            Connectors
          </a>
          <a className="set-tab" href="/admin/google">
            Google
          </a>
          <a className="set-tab active" aria-current="page" href="/admin/backups">
            Backups
          </a>
          <a className="set-tab" href="/admin/settings">
            Settings
          </a>
        </nav>
      </header>
      <main className="settings as-main">
        <section className="set-section">
          <div className="set-section-head">
            <h2 className="set-heading">Backups</h2>
            <Brief
              title="Backups"
              short="Everyone is backed up each night, to a folder you name."
              more={[
                "Pick a folder on another disk, or one that is copied elsewhere.",
                "Each person is one file, sealed. This computer cannot open it: only the key you keep can.",
                "Older days are removed once enough newer ones are there. Other files in the folder are left alone.",
                "To bring someone back: tenant restore, with the file, and the key when it asks for the passphrase.",
              ]}
            />
          </div>
          {now === null && !error && <p className="quiet">Loading.</p>}
          {now !== null && (
            <div className="set-card set-stack">
              <div className="set-row">
                <span className={now.problem ? "set-pill is-bad" : now.on ? "set-pill is-ok" : "set-pill"}>{howItStands(now)}</span>
                {now.on && (
                  <button
                    type="button"
                    className="button set-small"
                    disabled={busy || now.running}
                    onClick={() => void run(async () => setNow(backupsFrom(await call("POST", route + "/run"))), "The backup could not be started.")}
                  >
                    {now.running ? "Backing up" : "Back up now"}
                  </button>
                )}
              </div>
              {now.problem && !now.running && <p className="form-error">{now.problem}</p>}
              {now.files > 0 && <p className="set-hint">{inTheFolder(now)}</p>}
            </div>
          )}
          {now !== null && (
            <form className="set-card set-stack" onSubmit={save} aria-label="Where and when">
              <label className="field">
                <span className="field-label">Folder, its whole path</span>
                <input className="input" value={folder} disabled={busy} spellCheck={false} autoComplete="off" onChange={(e) => setFolder(e.target.value)} placeholder="/Volumes/Backup/Keystone" />
              </label>
              <div className="set-row">
                <label className="field">
                  <span className="field-label">Time</span>
                  <input className="input" type="time" value={at} disabled={busy} onChange={(e) => setAt(e.target.value)} />
                </label>
                <label className="field">
                  <span className="field-label">Days kept</span>
                  <input className="input" type="number" min={1} value={keep} disabled={busy} onChange={(e) => setKeep(e.target.value)} />
                </label>
              </div>
              <div className="set-row">
                <button type="submit" className="button button-primary" disabled={busy || !changed}>
                  <Icon name="check" size={16} />
                  Save
                </button>
              </div>
            </form>
          )}
          {now !== null && (
            <div className="set-card set-stack">
              {secret ? (
                <>
                  <p className="set-hint">Put this in your password manager. It is shown only now, and nothing opens a backup without it.</p>
                  <code className="ab-key">{secret}</code>
                  <div className="set-row">
                    <CopyButton text={secret} label="Copy the key" />
                    <button type="button" className="button set-small" onClick={() => setSecret("")}>
                      I have kept it
                    </button>
                  </div>
                </>
              ) : (
                <>
                  <div className="set-row">
                    <span className={now.keySet ? "set-pill is-ok" : "set-pill"}>{now.keySet ? "Key made" : "No key yet"}</span>
                    {!asking && (
                      <button type="button" className={now.keySet ? "button set-small" : "button button-primary set-small"} disabled={busy} onClick={() => (now.keySet ? setAsking(true) : makeKey())}>
                        {now.keySet ? "Make a new key" : "Make the key"}
                      </button>
                    )}
                    {asking && (
                      <>
                        <button type="button" className="button button-danger set-small" disabled={busy} onClick={makeKey}>
                          Make a new one
                        </button>
                        <button type="button" className="button set-small" onClick={() => setAsking(false)}>
                          Keep this one
                        </button>
                      </>
                    )}
                  </div>
                  {asking && <p className="set-hint">Backups made until now still need the old key. Keep both.</p>}
                </>
              )}
            </div>
          )}
          {error && (
            <p className="form-error" role="alert">
              {error}
            </p>
          )}
          {notice && (
            <p className="set-hint" role="status">
              {notice}
            </p>
          )}
        </section>
      </main>
    </div>
  );
}
