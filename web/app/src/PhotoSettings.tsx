import { useState } from "react";
import { ApiError, listSettings, setSetting, type Setting } from "./api";
import {
  choiceOf,
  cloudEdgeKey,
  cloudPerTokenKey,
  costLine,
  customLabel,
  customQualityLabel,
  localEdgeKey,
  localPerTokenKey,
  numberOf,
  optionLabel,
  phonePhoto,
  photoChoices,
  qualityChoices,
  qualityKey,
  qualityLabel,
  qualityLine,
  qualityOf,
} from "./photoSize";
import { said, Section, useLoaded, Waiting } from "./SettingsParts";
import "./photo-size.css";
import { Brief } from "./Info"; // a short line, the rest behind an i (decision 1089)

// Settings, Photo size (P9-06): how large a photo goes to a local model and
// to a cloud model, and how finely a shrunken photo is written. One card of
// dropdowns: the longest side for the model at home, the longest side for
// cloud models, each reading "Medium, 1,024 px" with about what a phone
// photo costs at that size under it, and the quality (the owner's canvas,
// "Settings: models and photo size in words", decision 1016; before it, two
// groups of five radio rows, and the quality only on General). It reads and
// keeps the three settings through GET and PUT /api/v1/settings, as the
// sections do; the choices and their words are in photoSize.ts, which has
// the tests. docs/architecture/uploads.md describes it.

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
  const quality = find(qualityKey);
  const sizes = photoChoices.map((c) => ({ value: String(c.edge), label: optionLabel(c) }));
  const sizeOf = (s: Setting) => {
    const c = choiceOf(s.value);
    return c ? String(c.edge) : null;
  };
  return (
    <Section title="Photo size" note="How large a photo is when a model sees it. Larger shows finer detail and costs more.">
      <div className="set-card ps-card">
        {local && (
          <ChoiceRow
            setting={local}
            label="For the model at home"
            options={sizes}
            chosen={sizeOf(local)}
            own={customLabel(local.value)}
            note={costLine(local.value, numberOf(find(localPerTokenKey)?.value), local.default)}
            failed="The photo size could not be changed."
            onChanged={changed}
            onSignedOut={onSignedOut}
          />
        )}
        {cloud && (
          <ChoiceRow
            setting={cloud}
            label="For cloud models"
            options={sizes}
            chosen={sizeOf(cloud)}
            own={customLabel(cloud.value)}
            note={costLine(cloud.value, numberOf(find(cloudPerTokenKey)?.value), cloud.default)}
            failed="The photo size could not be changed."
            onChanged={changed}
            onSignedOut={onSignedOut}
          />
        )}
        {quality && (
          <ChoiceRow
            setting={quality}
            label="Quality of a shrunken photo"
            options={qualityChoices.map((c) => ({ value: String(c.quality), label: qualityLabel(c) }))}
            chosen={qualityOf(quality.value) ? String(qualityOf(quality.value)?.quality) : null}
            own={customQualityLabel(quality.value)}
            note={qualityLine(quality.value, quality.default)}
            failed="The photo quality could not be changed."
            onChanged={changed}
            onSignedOut={onSignedOut}
          />
        )}
      </div>
      <Brief
        className="set-hint"
        title="Photo size"
        short="Your own photo is kept whole. Only what a model sees is made smaller."
        more={[
          "The chat shows the photo whole, and it can be downloaded whole.",
          `Token counts are estimates for a full phone photo, ${phonePhoto.width} by ${phonePhoto.height} pixels.`,
          "A smaller photo is never made larger, and a sideways phone photo is turned upright.",
          "Quality is for a photo stored as a JPEG. A PNG or a GIF has none.",
        ]}
      />
    </Section>
  );
}

type Option = { value: string; label: string };

/**
 * One setting as a row of the card: its name, a dropdown of its choices,
 * and a quiet line under it. chosen is the option the value is, or null for
 * a value typed elsewhere, shown as own. A choice is kept as soon as it is
 * made.
 */
function ChoiceRow({
  setting,
  label,
  options,
  chosen,
  own,
  note,
  failed,
  onChanged,
  onSignedOut,
}: {
  setting: Setting;
  label: string;
  options: Option[];
  chosen: string | null;
  own: string;
  note: string;
  failed: string;
  onChanged: (s: Setting) => void;
  onSignedOut: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);

  async function choose(value: string) {
    if (busy || chosen === value) return;
    setBusy(true);
    setError("");
    setSaved(false);
    try {
      onChanged(await setSetting(setting.key, value));
      setSaved(true);
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(said(e, failed));
    } finally {
      setBusy(false);
    }
  }

  const id = `ps-${setting.key.replace(/\W/g, "-")}`;
  return (
    <div className="ps-row">
      <label className="ps-name" htmlFor={id}>
        {label}
      </label>
      <div className="ps-pick">
        {/* A real select: a phone opens its own wheel for it, and a keyboard's arrows move through it. */}
        <select
          id={id}
          className="input ps-select"
          value={chosen ?? "own"}
          disabled={busy || !setting.changeable}
          aria-describedby={`${id}-note`}
          onChange={(e) => {
            if (e.target.value !== "own") void choose(e.target.value);
          }}
        >
          {options.map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
          {/* A value typed elsewhere is none of the choices: it is shown, and cannot be picked again from here. */}
          {chosen === null && (
            <option value="own" disabled>
              {own}
            </option>
          )}
        </select>
        <span id={`${id}-note`} className="set-hint ps-note">
          {!setting.changeable && "Set for the whole install by the admin. "}
          {note}
        </span>
        {error && (
          <p className="form-error" role="alert">
            {error}
          </p>
        )}
        <span className="set-ok ps-saved" role="status">
          {saved ? "Saved." : ""}
        </span>
      </div>
    </div>
  );
}
