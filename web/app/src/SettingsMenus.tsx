// Settings, Menus (P15-04): a page of Appearance. Each view the person has
// and may hide, with Show or Hide, and Up and Down for a row of the side
// menu. It keeps the person's own two settings, views.hidden and
// views.order, which only hide and reorder what is theirs. No mockup draws
// it: it follows the settings screens, and is provisional.
// views.ts works out the rows; docs/architecture/views.md describes it.

import { useEffect, useState } from "react";
import { ApiError } from "./api";
import { Icon } from "./Icon";
import { said, Section, Waiting } from "./SettingsParts";
import { hiddenWith, menuViews, orderWith, type MyView } from "./views";
import { keepMenus, refreshViews, useViews } from "./viewsCalls";
import "./views.css";

export function MenusSettings({ onSignedOut }: { onSignedOut: () => void }) {
  const views = useViews();
  const [failed, setFailed] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [told, setTold] = useState("");

  async function read() {
    setFailed(false);
    await refreshViews();
    setFailed(true); // only seen while there is still nothing to draw
  }
  useEffect(() => {
    void read();
  }, []);

  if (!views) {
    return (
      <Section title="Menus">
        <Waiting state={failed ? "failed" : "loading"} what="Your menus" onRetry={() => void read()} />
      </Section>
    );
  }
  const mine = views;
  const { side, settings } = menuViews(mine);

  async function keep(key: "views.hidden" | "views.order", value: string, words: string) {
    if (busy) return;
    setBusy(true);
    setError("");
    setTold("");
    try {
      await keepMenus(key, value);
      setTold(words);
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(said(e, "Your menus could not be changed."));
    } finally {
      setBusy(false);
    }
  }

  const row = (v: MyView, at: number, moves: boolean) => {
    const up = moves ? orderWith(mine, v.id, -1) : null;
    const down = moves ? orderWith(mine, v.id, 1) : null;
    return (
      <li key={v.id} className={v.hidden ? "vw-row is-hidden" : "vw-row"} data-view={v.id}>
        <span className="vw-name">{v.label}</span>
        {v.hidden && <span className="vw-tag">Hidden</span>}
        <span className="vw-acts">
          {moves && (
            <>
              <button type="button" className="icon-button" aria-label={`Move ${v.label} up`} title="Up" disabled={busy || up === null} onClick={() => up !== null && void keep("views.order", up, `${v.label} is number ${at} now.`)}>
                <Icon name="up" size={18} />
              </button>
              <button type="button" className="icon-button" aria-label={`Move ${v.label} down`} title="Down" disabled={busy || down === null} onClick={() => down !== null && void keep("views.order", down, `${v.label} is number ${at + 2} now.`)}>
                <Icon name="chevron" size={18} />
              </button>
            </>
          )}
          <button type="button" className="button set-small vw-toggle" aria-label={`${v.hidden ? "Show" : "Hide"} ${v.label}`} disabled={busy} onClick={() => void keep("views.hidden", hiddenWith(mine, v.id, !v.hidden), v.hidden ? `${v.label} is shown.` : `${v.label} is hidden.`)}>
            {v.hidden ? "Show" : "Hide"}
          </button>
        </span>
      </li>
    );
  };

  return (
    <Section title="Menus" note="What your menus show. Hiding something only tidies the menu: it stays yours, it goes on working, and its screen still opens from a link.">
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      <p className="offscreen" role="status">
        {told}
      </p>
      {side.length > 0 && (
        <div>
          <h3 className="sx-group-name">Side menu</h3>
          <ul className="set-card vw-list">{side.map((v, i) => row(v, i, true))}</ul>
        </div>
      )}
      {settings.length > 0 && (
        <div>
          <h3 className="sx-group-name">In Settings</h3>
          <ul className="set-card vw-list">{settings.map((v, i) => row(v, i, false))}</ul>
        </div>
      )}
      {side.length + settings.length === 0 && <p className="quiet">Your menus hold only your chats and Settings, which are always shown.</p>}
      <p className="set-hint">Chats and Settings are always shown.</p>
    </Section>
  );
}
