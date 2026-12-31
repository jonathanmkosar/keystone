// What went wrong, and the fixes that wait for a yes (P27-01,
// docs/architecture/fixes.md): the Skills page's third tab, and Not right
// under a reply. There is no mockup, so it is provisional.

import { useEffect, useState, type FormEvent } from "react";
import { Link } from "react-router";
import { ApiError } from "./api";
import { answerFix, listFixes, notRight, removeFix, runCases } from "./fixesCalls";
import { changedLines, inOrder, standing, yesWords, type FixCase, type Fixes, type FixThing } from "./fixesWords";
import { Icon } from "./Icon";
import { Info } from "./Info";
import { said } from "./Money";
import "./fixes.css";

function CopyWriteUp({ text }: { text: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <button type="button" className="button set-small" onClick={() => void navigator.clipboard.writeText(text).then(() => setCopied(true), () => {})}>
      {copied ? "Copied" : "Copy the write-up"}
    </button>
  );
}

function Change({ thing }: { thing: FixThing }) {
  const f = thing.fix;
  if (f.skill) {
    return (
      <div className="fix-change">
        <p className="fix-label">
          {f.skill_was ? "The skill" : "A new skill"}, “{f.skill.name}”: {f.skill.when}
        </p>
        <ul className="fix-lines">
          {changedLines(f.skill_was?.instructions ?? "", f.skill.instructions).map((l, i) => (
            <li key={i} className={"fix-line is-" + l.is}>
              {l.is !== "same" && <span className="offscreen">{l.is === "new" ? "Added: " : "Removed: "}</span>}
              {l.text || "\u00a0"}
            </li>
          ))}
        </ul>
      </div>
    );
  }
  const pair = f.setting ? { name: f.setting.title, was: f.setting.was || "empty", is: f.setting.value || "empty" } : f.fact ? { name: "What I remember", was: f.fact.was, is: f.fact.is } : null;
  return pair ? (
    <div className="fix-change">
      <p className="fix-label">{pair.name}</p>
      <ul className="fix-lines">
        <li className="fix-line is-gone">
          <span className="offscreen">Before: </span>
          {pair.was}
        </li>
        <li className="fix-line is-new">
          <span className="offscreen">After: </span>
          {pair.is}
        </li>
      </ul>
    </div>
  ) : null;
}

function Row({ thing, act, busy }: { thing: FixThing; act: (run: () => Promise<void>, fallback: string) => void; busy: boolean }) {
  const waits = thing.state === "proposed";
  return (
    <li className="set-item skill-row">
      <div className="set-item-main">
        <div className="style-row-head">
          <span className="style-row-name">{thing.what}</span>
          <span className="set-pill">{standing(thing)}</span>
        </div>
        {thing.note && <p className="style-row-text">“{thing.note}”</p>}
        {thing.says && <p className="style-row-text">{thing.says}</p>}
        {(waits || thing.state === "fixed") && <Change thing={thing} />}
        <p className="skill-row-use">
          <Link className="today-link" to={`/chats/${thing.chat_id}`}>
            {thing.chat_title || "The chat"}
          </Link>
          {thing.times > 1 && ` · ${thing.times} times`}
          {thing.fix.checks && <Info title="How it was tried" points={[`I asked a private model “${thing.fix.said}” again, and ran none of its steps.`, `What I looked for: ${thing.fix.checks}.`, "It failed before the change and passed after it. The case is kept, and tried again when the skill changes."]} />}
        </p>
      </div>
      <div className="style-row-actions">
        {waits && (
          <>
            <button type="button" className="button button-primary set-small" disabled={busy} onClick={() => act(() => answerFix(thing.id, "apply"), "It was not changed. Try again.")}>
              {yesWords(thing.fix)}
            </button>
            <button type="button" className="button set-small" disabled={busy} onClick={() => act(() => answerFix(thing.id, "decline"), "It could not be answered.")}>
              No
            </button>
          </>
        )}
        {(thing.state === "new" || thing.state === "looked") && thing.how !== "tool" && (
          <button type="button" className="button set-small" disabled={busy} onClick={() => act(() => answerFix(thing.id, "look"), "It could not be looked at.")}>
            {thing.state === "new" ? "Look now" : "Look again"}
          </button>
        )}
        {thing.fix.write_up && <CopyWriteUp text={thing.fix.write_up} />}
        {!waits && (
          <button type="button" className="button set-small" disabled={busy} onClick={() => act(() => removeFix(thing.id), "It could not be removed.")}>
            Remove
          </button>
        )}
      </div>
    </li>
  );
}

function Cases({ cases, running, onRun }: { cases: FixCase[]; running: boolean; onRun: () => void }) {
  if (cases.length === 0) return null;
  return (
    <section className="skills-found">
      <div className="fix-cases-head">
        <h2 className="set-subheading">Cases</h2>
        <Info title="Cases" points={["Each fix you said yes to keeps the request it came from, and what the reply must hold.", "They are tried again when a skill changes, on a private model that runs no step.", "Removing a fix removes its case."]} />
        <button type="button" className="button set-small" disabled={running} onClick={onRun}>
          {running ? "Trying them…" : "Try them all"}
        </button>
      </div>
      <ul className="set-card style-list">
        {cases.map((c) => (
          <li key={c.id} className="set-item skill-row">
            <div className="set-item-main">
              <div className="style-row-head">
                <span className="style-row-name">“{c.said}”</span>
                <span className="set-pill">{c.ok ? "Passes" : "Fails"}</span>
              </div>
              <p className="skill-row-use">
                {c.skill}: {c.says}.
              </p>
            </div>
          </li>
        ))}
      </ul>
    </section>
  );
}

const everyMs = 4000;

export function FixesTab({ onChanged, onSignedOut }: { /** A yes may have changed a skill. */ onChanged: () => void; onSignedOut: () => void }) {
  const [got, setGot] = useState<Fixes>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [since, setSince] = useState(0); // when Try them all was pressed

  function failed(e: unknown, fallback: string) {
    if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
    setError(said(e, fallback));
  }
  const read = () => listFixes().then(setGot, (e) => failed(e, "They could not be read."));
  useEffect(() => void read(), []); // eslint-disable-line react-hooks/exhaustive-deps

  const running = since > 0 && !!got && got.cases.some((c) => !c.ran || Date.parse(c.ran) < since);
  const waiting = running || !!got?.things.some((t) => t.state === "new");
  useEffect(() => {
    if (!waiting) return;
    const t = setInterval(() => void read(), everyMs);
    const end = setTimeout(() => setSince(0), 300_000); // a private model that is away does not keep the button
    return () => {
      clearInterval(t);
      clearTimeout(end);
    };
  }, [waiting]); // eslint-disable-line react-hooks/exhaustive-deps

  async function act(run: () => Promise<void>, fallback: string) {
    setBusy(true);
    setError("");
    try {
      await run();
      await read();
      onChanged();
    } catch (e) {
      failed(e, fallback);
    }
    setBusy(false);
  }
  if (!got) return error ? <p className="set-error" role="alert">{error}</p> : <p className="quiet" role="status">Loading.</p>;
  return (
    <>
      {error && <p className="set-error" role="alert">{error}</p>}
      {got.things.length === 0 ? (
        <div className="set-card set-empty">{got.on ? "Nothing went wrong. Press Not right under a reply that is." : "Learning from what goes wrong is off in Settings, under Memory."}</div>
      ) : (
        <ul className="set-card style-list" aria-label="What went wrong">
          {inOrder(got.things).map((t) => (
            <Row key={t.id} thing={t} busy={busy} act={(run, fallback) => void act(run, fallback)} />
          ))}
        </ul>
      )}
      <Cases
        cases={got.cases}
        running={running}
        onRun={() =>
          void act(async () => {
            const at = Date.now();
            await runCases();
            setSince(at);
          }, "They could not be tried.")
        }
      />
    </>
  );
}

/** Not right, under a reply: one press opens a line for what it should have been. */
export function useNotRight(chatId: string, turnId: string | undefined) {
  const [open, setOpen] = useState(false);
  const [note, setNote] = useState("");
  const [state, setState] = useState<"" | "busy" | "sent">("");
  const [error, setError] = useState("");
  async function send(e: FormEvent) {
    e.preventDefault();
    if (!turnId) return;
    setState("busy");
    setError("");
    try {
      await notRight(chatId, turnId, note.trim());
      setState("sent");
    } catch (err) {
      setError(said(err, "It was not sent. Try again."));
      setState("");
    }
  }
  const button = (
    <button type="button" className="copy-button" aria-label="Not right" title="Not right" aria-expanded={open} onClick={() => setOpen(!open)}>
      <Icon name="alert" size={14} />
      <span className="action-label">Not right</span>
    </button>
  );
  const form = !open ? null : state === "sent" ? (
    <p className="fix-sent" role="status">
      Thank you. I am looking at it. <Link to="/skills/fixes">See Fixes</Link>
    </p>
  ) : (
    <form className="fix-form" onSubmit={(e) => void send(e)}>
      <input className="input" autoFocus maxLength={2000} value={note} placeholder="What should it have been?" aria-label="What should it have been?" onChange={(e) => setNote(e.target.value)} />
      <button type="submit" className="button button-primary" disabled={state === "busy"}>
        Send
      </button>
      {error && (
        <span className="form-error" role="alert">
          {error}
        </span>
      )}
    </form>
  );
  return { button, form };
}
