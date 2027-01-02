// Google, on the admin's pages (decision 1106): the one OAuth client
// everyone here connects their Google account with. The admin copies the
// return address into Google's page, and gives back the client's ID and
// secret, typed or read out of the JSON file Google offers. The secret is
// sent once and no answer holds it. docs/architecture/google.md.

import { useEffect, useState, type FormEvent } from "react";
import { ApiError, call } from "./api";
import { Icon } from "./Icon";
import { Brief } from "./Info";
import { Mark } from "./Mark";
import { CopyButton } from "./Markdown";
import { readGoogleFile, returnFor, returnProblem } from "./googleClientWords";
import "./admin-settings.css";
import "./admin-connectors.css";

type Client = { id: string; secret_set: boolean; return: string };

const route = "/api/v1/admin/google";

/** Whether a page path is the admin's Google page. */
export function isAdminGooglePath(path: string): boolean {
  return path === "/admin/google";
}

function clientFrom(data: unknown): Client {
  const c = data as Partial<Client> | undefined;
  if (typeof c?.id !== "string" || typeof c.return !== "string") throw new ApiError("not-ready", 200);
  return { id: c.id, secret_set: c.secret_set === true, return: c.return };
}

function sentence(e: unknown, fallback: string): string {
  if (!(e instanceof ApiError) || !e.said) return fallback;
  return e.said.charAt(0).toUpperCase() + e.said.slice(1) + ".";
}

export function AdminGooglePage({ onSignedOut }: { onSignedOut: () => void }) {
  const [client, setClient] = useState<Client | null>(null);
  const [back, setBack] = useState("");
  const [id, setId] = useState("");
  const [secret, setSecret] = useState("");
  const [file, setFile] = useState("");
  const [busy, setBusy] = useState(false);
  const [asking, setAsking] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  function take(c: Client) {
    setClient(c);
    setId(c.id);
    setBack(c.return || returnFor(window.location.origin));
  }

  async function run(f: () => Promise<void>, fallback: string) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await f();
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(sentence(e, fallback));
    } finally {
      setBusy(false);
    }
  }

  useEffect(() => {
    void run(async () => take(clientFrom(await call("GET", route))), "The Google client could not be read.");
    // Read once, when the page opens.
  }, []);

  function read(text: string) {
    setNotice("");
    const got = readGoogleFile(text);
    if (typeof got === "string") {
      setFile(text);
      setError(text.trim() ? got : "");
      return;
    }
    setFile(""); // the secret does not stay on the page in plain sight
    setId(got.id);
    setSecret(got.secret);
    setError(got.returns.includes(back) ? "" : "Google does not have the return address above on this client yet. Add it there too.");
    setNotice("Filled in from Google's file. Save it.");
  }

  function save(e: FormEvent) {
    e.preventDefault();
    const typed = secret;
    void run(async () => {
      const kept = clientFrom(await call("PUT", route, { id: id.trim(), secret: typed.trim() || undefined, return: back.trim() }));
      setSecret("");
      take(kept);
      setNotice("Saved. Each person presses Connect Google in Settings, Connections.");
    }, "The Google client could not be saved.");
  }

  const wrong = back ? returnProblem(back) : "Open this page at the https:// address people use, or write it here.";
  const changed = !client || id.trim() !== client.id || back.trim() !== client.return || secret !== "";
  const ready = !busy && changed && !wrong && id.trim() !== "" && (secret !== "" || (client?.secret_set === true && id.trim() === client.id));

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
          <a className="set-tab active" aria-current="page" href="/admin/google">
            Google
          </a>
          <a className="set-tab" href="/admin/waymarks">
            Waymarks
          </a>
          <a className="set-tab" href="/admin/settings">
            Settings
          </a>
        </nav>
      </header>
      <main className="settings as-main">
        <section className="set-section">
          <div className="set-section-head">
            <h2 className="set-heading">Google</h2>
            <Brief
              title="Google"
              short="One Google client lets everyone here connect Gmail and Calendar."
              more={[
                "In Google's page, turn on the Gmail API and the Google Calendar API.",
                "Under Audience pick External, then Publish app: left in Testing, a sign-in ends after seven days.",
                "Under Clients make one of the type Web application, with the return address below.",
                "Google warns that the app is not verified. Each person passes it once, with Advanced.",
                "Each person signs in to their own account. You do not see it.",
              ]}
            />
          </div>
          {client === null && !error && <p className="quiet">Loading.</p>}
          {client !== null && (
            <form className="set-card set-stack" onSubmit={save} aria-label="The Google client">
              <div className="set-row">
                <span className={client.secret_set ? "set-pill is-ok" : "set-pill"}>{client.secret_set ? "Ready to connect" : "Not set up"}</span>
                <a className="button set-small" href="https://console.cloud.google.com/auth/clients" target="_blank" rel="noreferrer">
                  Open Google's page
                </a>
              </div>
              <label className="field">
                <span className="field-label">Return address, to add to the client in Google</span>
                <input className="input" value={back} disabled={busy} spellCheck={false} onChange={(e) => setBack(e.target.value)} placeholder="https://keystone.example/settings/connectors/google" />
              </label>
              {wrong ? <p className="set-hint">{wrong}</p> : <div className="set-row"><CopyButton text={back.trim()} label="Copy the return address" /></div>}
              <label className="field">
                <span className="field-label">Paste Google's JSON file here, or fill in the two below</span>
                <textarea className="input" rows={3} value={file} disabled={busy} spellCheck={false} autoComplete="off" onChange={(e) => read(e.target.value)} placeholder='{"web": {"client_id": "…"}}' />
              </label>
              <label className="field">
                <span className="field-label">Client ID</span>
                <input className="input" value={id} disabled={busy} spellCheck={false} autoComplete="off" onChange={(e) => setId(e.target.value)} />
              </label>
              <label className="field">
                <span className="field-label">Client secret</span>
                <input className="input" type="password" value={secret} disabled={busy} autoComplete="off" onChange={(e) => setSecret(e.target.value)} placeholder={client.secret_set ? "Stored. Type a new one to replace it" : ""} />
              </label>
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
              <div className="set-row">
                <button type="submit" className="button button-primary" disabled={!ready}>
                  <Icon name="check" size={16} />
                  Save
                </button>
                {client.secret_set &&
                  (asking ? (
                    <>
                      <button
                        type="button"
                        className="button button-danger set-small"
                        disabled={busy}
                        onClick={() =>
                          void run(async () => {
                            take(clientFrom(await call("DELETE", route)));
                            setAsking(false);
                            setNotice("Removed. Nobody's Google works here until a client is set again.");
                          }, "The Google client could not be removed.")
                        }
                      >
                        Remove for everyone
                      </button>
                      <button type="button" className="button set-small" onClick={() => setAsking(false)}>
                        Keep
                      </button>
                    </>
                  ) : (
                    <button type="button" className="button set-small" disabled={busy} onClick={() => setAsking(true)}>
                      Remove
                    </button>
                  ))}
              </div>
            </form>
          )}
          {client === null && error && (
            <p className="form-error" role="alert">
              {error}
            </p>
          )}
        </section>
      </main>
    </div>
  );
}
