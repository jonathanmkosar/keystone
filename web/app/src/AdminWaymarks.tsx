// Waymarks, on the admin's pages (decision 1131): one switch, which offers
// each person here a Waymarks of their own. It is the install's setting
// knowledge.waymarks_for_everyone, which Settings shows too, and holds at
// once. The admin does not see who uses it, or what anyone keeps there.

import { useEffect, useState } from "react";
import { ApiError } from "./api";
import { changeInstallSetting, listInstallSettings } from "./adminSettingsCalls";
import { Icon } from "./Icon";
import { Brief } from "./Info";
import { Mark } from "./Mark";
import { offerKey } from "./waymarksOwn";
import "./admin-settings.css";

/** Whether a page path is the admin's Waymarks page. */
export function isAdminWaymarksPath(path: string): boolean {
  return path === "/admin/waymarks";
}

export function AdminWaymarksPage({ onSignedOut }: { onSignedOut: () => void }) {
  const [on, setOn] = useState<boolean | null>(null);
  const [busy, setBusy] = useState(false);
  const [asking, setAsking] = useState(false);
  const [error, setError] = useState("");

  async function run(f: () => Promise<boolean>, fallback: string) {
    setBusy(true);
    setError("");
    setAsking(false);
    try {
      setOn(await f());
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(e instanceof ApiError && e.said ? e.said : fallback);
    } finally {
      setBusy(false);
    }
  }

  useEffect(() => {
    void run(async () => (await listInstallSettings()).find((s) => s.key === offerKey)?.value === "true", "Waymarks could not be read.");
    // Read once, when the page opens.
  }, []);

  const turn = (to: boolean) => void run(async () => (await changeInstallSetting(offerKey, String(to))).setting.value === "true", "Waymarks could not be changed.");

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
          <a className="set-tab" href="/admin/google">
            Google
          </a>
          <a className="set-tab active" aria-current="page" href="/admin/waymarks">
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
            <h2 className="set-heading">Waymarks</h2>
            <Brief
              title="Waymarks"
              short="Each person here may keep their memory in a wiki of their own."
              more={[
                "Keystone runs one for each person who chooses it, on this computer.",
                "Each person chooses in Settings, Connectors. Nobody is moved to it.",
                "Its pages are plain files in the data folder, which Keystone does not encrypt. Use it where the disk is encrypted.",
                "Turned off, nobody's can be read until it is on again. Nothing is deleted.",
              ]}
            />
          </div>
          {on === null && !error && <p className="quiet">Loading.</p>}
          {on !== null && (
            <div className="set-card set-stack">
              <div className="set-row">
                <span className={on ? "set-pill is-ok" : "set-pill"}>{on ? "On" : "Off"}</span>
              </div>
              <div className="set-row">
                {!on && (
                  <button type="button" className="button button-primary" disabled={busy} onClick={() => turn(true)}>
                    <Icon name="check" size={16} />
                    Turn on
                  </button>
                )}
                {on && !asking && (
                  <button type="button" className="button set-small" disabled={busy} onClick={() => setAsking(true)}>
                    Turn off
                  </button>
                )}
                {on && asking && (
                  <>
                    <button type="button" className="button button-danger set-small" disabled={busy} onClick={() => turn(false)}>
                      Turn off for everyone
                    </button>
                    <button type="button" className="button set-small" onClick={() => setAsking(false)}>
                      Keep
                    </button>
                  </>
                )}
              </div>
              {on && <p className="set-hint">Each person presses Use Waymarks in Settings, Connectors.</p>}
            </div>
          )}
          {error && (
            <p className="form-error" role="alert">
              {error}
            </p>
          )}
        </section>
      </main>
    </div>
  );
}
