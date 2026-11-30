import { useState } from "react";
import { ApiError, listSettings, setSetting, type Setting } from "./api";
import { Icon } from "./Icon";
import {
  choiceLine,
  choiceOf,
  cloudEdgeKey,
  cloudPerTokenKey,
  customLabel,
  localEdgeKey,
  localPerTokenKey,
  numberOf,
  phonePhoto,
  photoChoices,
} from "./photoSize";
import { said, Section, useLoaded, Waiting } from "./SettingsParts";
import "./photo-size.css";

// Settings, Photo size (P9-06): how large a photo goes to a local model and
// to a cloud model, each a choice of five sizes. It reads and keeps the two
// settings through GET and PUT /api/v1/settings, as General does; the
// choices and their words are in photoSize.ts, which has the tests. There
// is no settings mockup (P1-07), so it is built from the design tokens and
// is provisional. docs/architecture/uploads.md describes it.

type Props = {
  onSignedOut: () => void;
};

async function readPhotoSettings(): Promise<Setting[]> {
  return (await listSettings()).settings;
}

export function PhotoSettings({ onSignedOut }: Props) {
  const [loaded, reload, put] = useLoaded<Setting[]>(readPhotoSettings, onSignedOut);
  if (loaded.state !== "ready") {
    return (
      <Section title="Photo size">
        <Waiting state={loaded.state} what="Your photo sizes" onRetry={reload} />
      </Section>
    );
  }
  const all = loaded.data;
  const find = (key: string) => all.find((s) => s.key === key);
  const changed = (next: Setting) => put(all.map((s) => (s.key === next.key ? next : s)));
  const local = find(localEdgeKey);
  const cloud = find(cloudEdgeKey);
  return (
    <>
      <Section
        title="Photo size"
        note="Photos are made smaller before they go to a model, so a reply comes sooner and costs less. The photo you added is kept as it came: the chat shows it whole, and it can be downloaded whole."
      />
      {local && (
        <Choices
          setting={local}
          title="Local models"
          note="Models on your own computers. A large photo is slow for them, and holds up every other chat while it is read."
          perToken={numberOf(find(localPerTokenKey)?.value)}
          onChanged={changed}
          onSignedOut={onSignedOut}
        />
      )}
      {cloud && (
        <Choices
          setting={cloud}
          title="Cloud models"
          note="Models a provider runs for you. Most shrink a large photo themselves; the newest can read finer detail, at more tokens a photo."
          perToken={numberOf(find(cloudPerTokenKey)?.value)}
          onChanged={changed}
          onSignedOut={onSignedOut}
        />
      )}
      <p className="set-hint">
        Token counts are estimates for a full phone photo, {phonePhoto.width} by {phonePhoto.height} pixels. A smaller photo is never made larger, and a
        sideways phone photo is turned upright. How finely a shrunken photo is written is in Models and thinking, under Advanced.
      </p>
    </>
  );
}

/** One class's five sizes, as a group of radio rows. A choice is kept as soon as it is made. */
function Choices({
  setting,
  title,
  note,
  perToken,
  onChanged,
  onSignedOut,
}: {
  setting: Setting;
  title: string;
  note: string;
  perToken: number;
  onChanged: (s: Setting) => void;
  onSignedOut: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  const chosen = choiceOf(setting.value);

  async function choose(edge: number) {
    if (busy || (chosen && chosen.edge === edge)) return;
    setBusy(true);
    setError("");
    setSaved(false);
    try {
      onChanged(await setSetting(setting.key, String(edge)));
      setSaved(true);
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(said(e, "The photo size could not be changed."));
    } finally {
      setBusy(false);
    }
  }

  const id = `ps-${setting.key.replace(/\W/g, "-")}`;
  return (
    <Section title={title} note={note}>
      <div className="set-card ps-choices" role="radiogroup" aria-labelledby={`${id}-name`} aria-busy={busy}>
        <span id={`${id}-name`} hidden>
          {`Photo size for ${title.toLowerCase()}`}
        </span>
        {!setting.changeable && <p className="set-hint ps-locked">Set for the whole install by the admin.</p>}
        {photoChoices.map((c) => {
          const on = chosen?.edge === c.edge;
          return (
            <button
              key={c.edge}
              type="button"
              role="radio"
              aria-checked={on}
              className={on ? "ps-choice is-on" : "ps-choice"}
              disabled={busy || !setting.changeable}
              onClick={() => void choose(c.edge)}
            >
              <span className="ps-choice-text">
                <span className="ps-choice-name">
                  {c.label}
                  {String(c.edge) === setting.default && <span className="ps-default">Default</span>}
                </span>
                <span className="set-hint">{choiceLine(c.edge, perToken)}</span>
              </span>
              <span className="ps-mark" aria-hidden="true">
                {on && <Icon name="check" size={16} />}
              </span>
            </button>
          );
        })}
        {chosen === null && (
          <div className="ps-choice is-on ps-custom" role="radio" aria-checked={true} aria-disabled={true}>
            <span className="ps-choice-text">
              <span className="ps-choice-name">{customLabel(setting.value)}</span>
              <span className="set-hint">Typed in Models and thinking. Pick a size above to use one of these instead.</span>
            </span>
            <span className="ps-mark" aria-hidden="true">
              <Icon name="check" size={16} />
            </span>
          </div>
        )}
      </div>
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      <span className="set-ok" role="status">
        {saved ? "Saved." : ""}
      </span>
    </Section>
  );
}
