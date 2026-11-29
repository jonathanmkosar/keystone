// Settings → General → Browser use → Signed-in sites (P10-09): each site the
// agent's browser keeps the person's sign-in for, with when it was last
// used, Sign in again, Sensitive and Forget, and Add a site. Adding a site,
// or signing in again, opens the sign-in view (SignInView.tsx). Drawn at
// the top of the Browser use group, from GET /api/v1/browser/sites. Built
// from the tokens as rows of the General screen, with no mockup:
// provisional on the agent mockups (P1-05).

import { useEffect, useId, useRef, useState } from "react";
import { ApiError } from "./api";
import { addSite, forgetSite, listSites, openSignIn, setSensitive } from "./signInCalls";
import { siteLine, words, type Site, type SitesReply } from "./signInWords";
import { SignInView } from "./SignInView";
import { SitePassword } from "./SitePassword"; // P10-10
import { said } from "./SettingsParts";

// browserUse is agents.browser_use's value as the row below shows it, so
// switching browser use on or off reads the sites again at once.
export function SignedInSites({ browserUse, onSignedOut }: { browserUse: string; onSignedOut: () => void }) {
  const [data, setData] = useState<SitesReply>();
  const [error, setError] = useState("");
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [domain, setDomain] = useState("");
  const [signing, setSigning] = useState<string>();
  const id = useId();
  const signedOut = useRef(onSignedOut);
  signedOut.current = onSignedOut;

  async function load() {
    try {
      const r = await listSites();
      setData(r);
      if (r.signing) setSigning(r.signing);
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") signedOut.current();
      else setError("Your signed-in sites could not be read.");
    }
  }

  useEffect(() => {
    void load();
  }, [browserUse]);

  async function run(what: () => Promise<void>, failed: string) {
    if (busy) return;
    setBusy(true);
    setError("");
    setNote("");
    try {
      await what();
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(said(e, failed));
    } finally {
      setBusy(false);
    }
  }

  const signIn = (site: Site) =>
    run(async () => {
      await openSignIn(site.id);
      setSigning(site.domain);
    }, `The sign-in view for ${site.domain} could not be opened.`);

  const add = () =>
    run(async () => {
      const site = await addSite(domain);
      setDomain("");
      await load();
      await openSignIn(site.id);
      setSigning(site.domain);
    }, "The site could not be added.");

  if (!data && !error) return null;
  const now = new Date();
  return (
    <div className="sg-row signed-in-sites" data-setting="browser.signed_in_sites">
      <div className="sg-head">
        <span className="sg-title">
          <span className="sg-open" id={`${id}-name`}>
            {words.title}
          </span>
        </span>
        <span className="sg-line" id={`${id}-line`}>
          {words.about}
        </span>
      </div>
      {data && (
        <ul className="sis-list" aria-labelledby={`${id}-name`}>
          {data.sites.length === 0 && <li className="sis-none">{data.browser_use ? words.none : words.off}</li>}
          {data.sites.map((s) => (
            <li key={s.id} className="sis-site">
              <span className="sis-main">
                <span className="sis-domain">{s.domain}</span>
                <span className="sis-line">{siteLine(s, now)}</span>
              </span>
              <span className="sis-acts">
                <button type="button" className="button sis-button" disabled={busy || !data.browser_use} onClick={() => void signIn(s)}>
                  {s.signed_in ? words.signInAgain : words.signIn}
                </button>
                <label className="sis-sensitive" title={words.sensitiveLine}>
                  <input
                    type="checkbox"
                    checked={s.sensitive}
                    disabled={busy}
                    onChange={(e) =>
                      void run(async () => {
                        const next = await setSensitive(s.id, e.target.checked);
                        setData({ ...data, sites: data.sites.map((x) => (x.id === next.id ? next : x)) });
                      }, "The site could not be changed.")
                    }
                  />
                  {words.sensitive}
                </label>
                <button
                  type="button"
                  className="sg-act sis-forget"
                  disabled={busy}
                  onClick={() => {
                    if (!window.confirm(words.forgetAsk(s.domain))) return;
                    void run(async () => {
                      await forgetSite(s.id);
                      setNote(`${s.domain} is forgotten.`);
                      await load();
                    }, "The site could not be forgotten.");
                  }}
                >
                  {words.forget}
                </button>
              </span>
              {/* P10-10: the site's saved password (SitePassword.tsx). */}
              <SitePassword
                site={s}
                busy={busy}
                onSignedOut={onSignedOut}
                onChanged={(next, said) => {
                  setData({ ...data, sites: data.sites.map((x) => (x.id === next.id ? next : x)) });
                  if (said) setNote(said);
                }}
              />
            </li>
          ))}
        </ul>
      )}
      {data?.browser_use && (
        <form
          className="sis-add"
          onSubmit={(e) => {
            e.preventDefault();
            if (domain.trim() !== "") void add();
          }}
        >
          <input
            className="input sis-input"
            type="text"
            inputMode="url"
            aria-label={words.addLabel}
            placeholder="example.com"
            value={domain}
            disabled={busy}
            spellCheck={false}
            autoComplete="off"
            autoCapitalize="off"
            onChange={(e) => setDomain(e.target.value)}
          />
          <button type="submit" className="button" disabled={busy || domain.trim() === ""}>
            {words.add}
          </button>
        </form>
      )}
      <p className="set-hint sis-note" role="status">
        {note}
      </p>
      {error && (
        <p className="form-error sg-error" role="alert">
          {error}
        </p>
      )}
      {signing && (
        <SignInView
          domain={signing}
          onSignedOut={onSignedOut}
          onClosed={(said) => {
            setSigning(undefined);
            setNote(said);
            void load();
          }}
        />
      )}
    </div>
  );
}
