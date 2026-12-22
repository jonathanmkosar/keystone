// Models and keys, Paste JSON (decision 1087): a box that takes a model's
// entry, or several, says what it found, and adds them one at a time through
// the route the form uses. A name that is taken is replaced, and the box says
// so before anything is sent. What is read is modelJson.ts's.
import { useState, type FormEvent } from "react";
import { addModel, ApiError, replaceModel, type ModelEntry } from "./api";
import { entryTitle, parseModels, pasteButton, pasteExample } from "./modelJson";
import { said } from "./SettingsParts";

export function ModelPaste({ taken, onSignedOut, onCancel, onSaved }: { taken: string[]; onSignedOut: () => void; onCancel: () => void; onSaved: (whole: boolean) => void }) {
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const { entries, problem: unread } = parseModels(text);

  async function save(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setProblem("");
    const left: ModelEntry[] = [];
    const reasons: string[] = [];
    for (const entry of entries) {
      try {
        await (taken.includes(entry.name) ? replaceModel(entry) : addModel(entry));
      } catch (err) {
        if (err instanceof ApiError && err.kind === "signed-out") return onSignedOut();
        left.push(entry);
        reasons.push(`${entryTitle(entry)}: ${said(err, "The model could not be saved.")}`);
      }
    }
    setBusy(false);
    if (left.length > 0) {
      // What was saved leaves the box; what was not stays, to be put right.
      setText(JSON.stringify(left.length === 1 ? left[0] : left, null, 2));
      setProblem(reasons.join(" "));
    }
    onSaved(left.length === 0);
  }

  return (
    <form className="set-card set-stack" onSubmit={save}>
      <h3 className="set-subheading">Paste JSON</h3>
      <label className="field">
        <span className="field-label">One model, or several</span>
        <textarea
          className="textarea textarea-tall set-mono"
          value={text}
          disabled={busy}
          placeholder={pasteExample}
          autoComplete="off"
          autoCapitalize="off"
          autoCorrect="off"
          spellCheck={false}
          onChange={(e) => {
            setText(e.target.value);
            setProblem("");
          }}
        />
        <span className="set-hint">A model names its key, such as provider.example. Never paste the key itself here: store it above.</span>
      </label>
      {entries.length > 0 && (
        <ul className="set-paste-found" role="status">
          {entries.map((m) => (
            <li key={m.name}>
              {entryTitle(m)}
              {taken.includes(m.name) && <span className="set-hint"> is already here, and is replaced</span>}
            </li>
          ))}
        </ul>
      )}
      {(problem || unread) && (
        <p className="form-error" role="alert">
          {problem || unread}
        </p>
      )}
      <div className="set-row">
        <button type="submit" className="button button-primary" disabled={busy || entries.length === 0}>
          {pasteButton(entries.length)}
        </button>
        <button type="button" className="button" disabled={busy} onClick={onCancel}>
          Cancel
        </button>
      </div>
    </form>
  );
}
