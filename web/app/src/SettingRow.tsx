import { Fragment, useEffect, useId, useState } from "react";
import { ApiError, resetSetting, setSetting, type Setting } from "./api";
import { Icon } from "./Icon";
import { said } from "./SettingsParts";
import { hitLine, marked, moreOf, optionText, rowOf } from "./settingsView";
import "./settings-sections.css";

// One setting, as every settings section, the search and What you changed
// draw it (P11-04, P10-18): a name, one short line and its value, with the
// long explanation, the box to change it in, its default and its key opened
// in place. A switch is flipped and a choice of options picked where they
// are. What a row and its opened part show is worked out in settingsView.ts,
// which has the tests; this file draws it.
// docs/architecture/settings-screens.md describes it, and decision 0560 says
// why a row opens in place.

/** One setting's change in flight: what is typed and not yet kept, and how the last try went. */
export type Change = {
  draft: string | null;
  setDraft: (v: string | null) => void;
  busy: boolean;
  error: string;
  /** True for a moment after a value was kept. */
  saved: boolean;
  save: (value: string) => void;
  /** Keeps what was typed, when it differs from what is stored. */
  keep: () => void;
  reset: () => void;
};

export function useChange(setting: Setting, onChanged: (s: Setting) => void, onSignedOut: () => void): Change {
  const [draft, setDraft] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);

  useEffect(() => {
    if (!saved) return;
    const t = setTimeout(() => setSaved(false), 2500);
    return () => clearTimeout(t);
  }, [saved]);

  async function run(change: () => Promise<Setting>) {
    if (busy) return;
    setBusy(true);
    setError("");
    setSaved(false);
    try {
      onChanged(await change());
      setDraft(null);
      setSaved(true);
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(said(e, "The setting could not be changed."));
    } finally {
      setBusy(false);
    }
  }
  const save = (value: string) => void run(() => setSetting(setting.key, value));
  return {
    draft,
    setDraft,
    busy,
    error,
    saved,
    save,
    keep: () => {
      if (draft !== null && draft !== setting.value) save(draft);
      else setDraft(null);
    },
    reset: () => void run(() => resetSetting(setting.key)),
  };
}

/** Text with the words of a search lit. */
export function Marked({ text, words }: { text: string; words: string[] }) {
  if (words.length === 0) return <>{text}</>;
  return (
    <>
      {marked(text, words).map((p, i) => (p.mark ? <mark key={i}>{p.text}</mark> : <Fragment key={i}>{p.text}</Fragment>))}
    </>
  );
}

/** A switch, flipped where it is. */
function Switch({ setting, change, labelledBy }: { setting: Setting; change: Change; labelledBy: string }) {
  const on = setting.value === "true";
  return (
    <button
      type="button"
      role="switch"
      aria-checked={on}
      aria-labelledby={labelledBy}
      className={on ? "set-switch sg-switch is-on" : "set-switch sg-switch"}
      disabled={change.busy}
      onClick={() => change.save(on ? "false" : "true")}
    >
      <span className="set-switch-knob" />
    </button>
  );
}

/** A choice of options, picked where it is: kept when it is made. */
function Pick({ setting, change, labelledBy }: { setting: Setting; change: Change; labelledBy: string }) {
  return (
    <select className="input sg-pick" aria-labelledby={labelledBy} value={setting.value} disabled={change.busy} onChange={(e) => change.save(e.target.value)}>
      {setting.options.map((o) => (
        <option key={o} value={o}>
          {optionText(o)}
        </option>
      ))}
    </select>
  );
}

/**
 * The box a value is changed in, inside the opened row: a box of several
 * lines for a long text, or one line. What is typed is kept when the person
 * presses Enter or leaves the box. Nothing here takes the focus by itself.
 */
function Editor({ setting, change, labelledBy }: { setting: Setting; change: Change; labelledBy: string }) {
  const row = rowOf(setting);
  const shown = change.draft ?? setting.value;
  if (row.control === "long-text") {
    return (
      <textarea
        className="input set-text sg-long"
        rows={6}
        aria-labelledby={labelledBy}
        value={shown}
        disabled={change.busy}
        spellCheck={false}
        onChange={(e) => change.setDraft(e.target.value)}
        onBlur={change.keep}
      />
    );
  }
  return (
    <input
      className={row.control === "text" ? "input sg-text" : "input sg-number"}
      type="text"
      inputMode={setting.type === "int" ? "numeric" : setting.type === "float" ? "decimal" : undefined}
      aria-labelledby={labelledBy}
      value={shown}
      placeholder={setting.default === "" ? "Empty" : undefined}
      disabled={change.busy}
      spellCheck={false}
      autoComplete="off"
      autoCapitalize="off"
      onChange={(e) => change.setDraft(e.target.value)}
      onBlur={change.keep}
      onKeyDown={(e) => {
        if (e.key === "Enter") {
          e.preventDefault();
          change.keep();
        }
      }}
    />
  );
}

/** Copies a setting's key, for the admin who wants it in a command or a note. */
function CopyKey({ text }: { text: string }) {
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (!copied) return;
    const t = setTimeout(() => setCopied(false), 2000);
    return () => clearTimeout(t);
  }, [copied]);
  return (
    <button
      type="button"
      className="sg-act"
      onClick={() => {
        void navigator.clipboard?.writeText(text).then(
          () => setCopied(true),
          () => undefined,
        );
      }}
    >
      <Icon name={copied ? "check" : "copy"} size={14} />
      <span role="status">{copied ? "Copied" : "Copy"}</span>
    </button>
  );
}

type RowProps = {
  setting: Setting;
  onChanged: (s: Setting) => void;
  onSignedOut: () => void;
  /** The words of a search, lit in the name and the line. */
  words?: string[];
  /** Where the setting lives, over its name, in search results and What you changed. */
  crumb?: string;
  /** A small tag beside the crumb: Advanced, or Set by the admin. */
  tag?: string;
};

/**
 * One setting. Closed, it is a name, one short line and the value: the
 * whole row opens it, a switch is flipped where it is and a choice picked
 * where it is. Open, it adds the full explanation, the box to change the
 * value in, the default with a way back to it, and the key.
 */
export function SettingRow({ setting, onChanged, onSignedOut, words = [], crumb, tag }: RowProps) {
  const change = useChange(setting, onChanged, onSignedOut);
  const [open, setOpen] = useState(false);
  const id = useId();
  const row = rowOf(setting);
  const more = moreOf(setting);
  const name = `${id}-name`;
  // A choice of options is picked in the row, so the opened part has no second box for it.
  const picks = row.control === "select" && setting.changeable;
  const line = words.length > 0 ? hitLine(setting, words) : row.line;
  return (
    <div className={open ? "sg-row is-open" : "sg-row"} data-setting={row.key} data-type={setting.type} data-control={row.control}>
      <div className="sg-head">
        {crumb && (
          <span className="sg-crumb">
            {crumb}
            {tag && <span className="sg-tag">{tag}</span>}
          </span>
        )}
        <span className="sg-title">
          <button type="button" className="sg-open" id={name} aria-expanded={open} aria-controls={open ? `${id}-more` : undefined} aria-describedby={`${id}-line`} onClick={() => setOpen(!open)}>
            <Marked text={row.title} words={words} />
          </button>
          {row.changed && <span className="sg-changed">Changed</span>}
        </span>
        <span className="sg-side">
          {row.flips ? (
            <Switch setting={setting} change={change} labelledBy={name} />
          ) : picks ? (
            <Pick setting={setting} change={change} labelledBy={name} />
          ) : (
            <span className="sg-now">{row.value}</span>
          )}
          <Icon name="chevron" size={16} />
        </span>
        <span className="sg-line" id={`${id}-line`}>
          <Marked text={line} words={words} />
        </span>
      </div>
      {change.error && (
        <p className="form-error sg-error" role="alert">
          {change.error}
        </p>
      )}
      {open && (
        <div className="sg-more" id={`${id}-more`} role="group" aria-labelledby={name}>
          {more.about !== "" && <p className="sg-about">{more.about}</p>}
          {more.editable && !picks && (
            <div className="sg-edit">
              <Editor setting={setting} change={change} labelledBy={name} />
              <span className="sg-edit-notes">
                {more.hint && <span className="set-hint">{more.hint}</span>}
                <span className="set-ok" role="status">
                  {change.saved ? "Saved." : ""}
                </span>
              </span>
            </div>
          )}
          {more.text && <p className="sg-text-shown">{more.text}</p>}
          {more.who && <p className="set-hint">{more.who}</p>}
          <dl className="sg-facts">
            <div className="sg-fact">
              <dt>Default</dt>
              <dd className="set-mono">{more.default}</dd>
              {more.canReset && (
                <button type="button" className="sg-act sg-reset" disabled={change.busy} onClick={change.reset}>
                  Reset to default
                </button>
              )}
            </div>
            <div className="sg-fact">
              <dt>Key</dt>
              <dd className="set-mono">
                {/* A long key breaks after a dot or an underscore, not inside a word. */}
                {more.key.split(/(?<=[._])/).map((part, i) => (
                  <Fragment key={i}>
                    {i > 0 && <wbr />}
                    {part}
                  </Fragment>
                ))}
              </dd>
              <CopyKey text={more.key} />
            </div>
          </dl>
        </div>
      )}
    </div>
  );
}
