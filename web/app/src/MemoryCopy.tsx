// The two cards of a copy of a whole memory (P28-01): saving one, sealed or
// open, and giving the passphrase of a sealed one that is brought in.

import { useState } from "react";
import { Icon } from "./Icon";
import { Info } from "./Info";
import { bringInCopy, copyMemory, memoryExportURL } from "./memoryCalls";
import { copyWords, passphraseWrong } from "./copyWords";
import { exportWords, type ImportDone } from "./memoryPages";

function Passphrase({ value, fresh, onChange }: { value: string; fresh: boolean; onChange: (v: string) => void }) {
  const [shown, setShown] = useState(false);
  return (
    <div className="mem-pass">
      <input
        type={shown ? "text" : "password"}
        className="input"
        aria-label="Passphrase"
        placeholder="Passphrase"
        autoComplete={fresh ? "new-password" : "current-password"}
        autoCapitalize="off"
        spellCheck={false}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
      <button type="button" className="mem-link" aria-pressed={shown} onClick={() => setShown(!shown)}>
        {shown ? "Hide" : "Show"}
      </button>
    </div>
  );
}

export function SaveCopy({ pages, onSaid, onFailed, onClose }: { pages: boolean; onSaid: (words: string) => void; onFailed: (e: unknown, words: string) => void; onClose: () => void }) {
  const [passphrase, setPassphrase] = useState("");
  const [busy, setBusy] = useState(false);
  const wrong = passphraseWrong(passphrase);

  async function save(under: string) {
    setBusy(true);
    try {
      const { name, file } = await copyMemory(under);
      const url = URL.createObjectURL(file);
      const a = document.createElement("a");
      a.href = url;
      a.download = name;
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 60_000);
      onSaid(under === "" ? copyWords.open : copyWords.sealed);
      onClose();
    } catch (e) {
      onFailed(e, "The copy could not be made.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <form
      className="mem-on mem-copy"
      aria-label={copyWords.title}
      onSubmit={(e) => {
        e.preventDefault();
        if (!wrong && !busy) void save(passphrase);
      }}
    >
      <p>
        {copyWords.short} <Info title={copyWords.title} points={[...copyWords.points]} />
      </p>
      <Passphrase value={passphrase} fresh onChange={setPassphrase} />
      {passphrase !== "" && wrong && <p className="quiet mem-small">{wrong}</p>}
      <div className="mem-copy-actions">
        <button type="submit" className="button button-primary" disabled={busy || wrong !== ""}>
          <Icon name="download" size={16} />
          {busy ? "Saving" : "Save"}
        </button>
        <button type="button" className="button" onClick={onClose}>
          Cancel
        </button>
      </div>
      <div className="mem-copy-other">
        <button type="button" className="mem-link" disabled={busy} onClick={() => void save("")}>
          Not sealed, for another assistant
        </button>
        {pages && (
          <a
            className="mem-link"
            href={memoryExportURL}
            download
            onClick={() => {
              onSaid(exportWords);
              onClose();
            }}
          >
            Only the pages, as Markdown
          </a>
        )}
      </div>
    </form>
  );
}

export function OpenCopy({ file, onDone, onFailed, onClose }: { file: File; onDone: (d: ImportDone) => void; onFailed: (e: unknown, words: string) => void; onClose: () => void }) {
  const [passphrase, setPassphrase] = useState("");
  const [busy, setBusy] = useState(false);
  return (
    <form
      className="mem-on mem-copy"
      aria-label="Bring in a sealed copy"
      onSubmit={(e) => {
        e.preventDefault();
        setBusy(true);
        bringInCopy(file, passphrase)
          .then(onDone, (e) => onFailed(e, "The copy could not be brought in. Nothing was changed."))
          .finally(() => setBusy(false));
      }}
    >
      <p>
        {copyWords.bring} <span className="mem-mono">{file.name}</span>
      </p>
      <Passphrase value={passphrase} fresh={false} onChange={setPassphrase} />
      <div className="mem-copy-actions">
        <button type="submit" className="button button-primary" disabled={busy || passphrase === ""}>
          {busy ? "Bringing in" : "Bring in"}
        </button>
        <button type="button" className="button" onClick={onClose}>
          Cancel
        </button>
      </div>
    </form>
  );
}
