// The Skills and Hooks settings screens (P26). A skill is how the person
// wants a kind of work done; a hook is their own check on a tool call. Each
// screen lists them with a switch, and makes, changes and removes them.
// There is no mockup, so they are drawn like Styles and are provisional.

import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { Link } from "react-router";
import { ApiError, listToolPolicies } from "./api";
import { Brief } from "./Info"; // a short line, the rest behind an i (decision 1089)
import {
  addHook,
  addSkill,
  changeHook,
  changeSkill,
  listHooks,
  listSkills,
  removeHook,
  removeSkill,
  skillBack,
  type Hook,
  type HookChange,
  type HookList,
  type Skill,
  type SkillChange,
  type SkillList,
} from "./skillCalls";
import { hookUse, isSkillFile, skillUse, wordsOf } from "./skillWords";
import "./style-presets.css";
import "./skills.css";

function said(e: unknown, fallback: string): string {
  if (e instanceof ApiError) {
    if (e.said && e.status >= 400 && e.status < 500 && e.status !== 404) {
      const t = e.said.trim();
      return t.charAt(0).toUpperCase() + t.slice(1) + (/[.!?]$/.test(t) ? "" : ".");
    }
    if (e.kind === "not-ready") return "The server did not answer. Check that it is running.";
  }
  return fallback;
}

type Out = { onSignedOut: () => void };

/** Runs one thing at a time and says why when it did not work. */
function useAct(onSignedOut: () => void) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function act(run: () => Promise<void>, fallback: string) {
    setBusy(true);
    setError("");
    try {
      await run();
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setError(said(e, fallback));
    } finally {
      setBusy(false);
    }
  }
  return { busy, error, act };
}

function Problem({ text }: { text: string }) {
  return text === "" ? null : (
    <span className="form-error" role="alert">
      {text}
    </span>
  );
}

/** A list read from the server, or why there is none. */
function Screen<L>({ title, short, more, read, children, onSignedOut }: { title: string; short: string; more: ReactNode[]; read: () => Promise<L>; children: (list: L, reload: () => Promise<void>) => ReactNode } & Out) {
  const [list, setList] = useState<L>();
  const [failed, setFailed] = useState(false);
  const load = async () => {
    try {
      setList(await read());
      setFailed(false);
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setFailed(true);
    }
  };
  useEffect(() => void load(), []);
  return (
    <section className="set-section">
      <div className="set-section-head">
        <h2 className="set-heading">{title}</h2>
        <Brief title={title} short={short} more={more} />
      </div>
      {list !== undefined ? (
        children(list, load)
      ) : failed ? (
        <div className="set-card set-empty">
          <p>They could not be read. Check that the server is running.</p>
          <button type="button" className="button" onClick={() => void load()}>
            Try again
          </button>
        </div>
      ) : (
        <p className="set-note" role="status">
          Loading.
        </p>
      )}
    </section>
  );
}

/** One row: its name, its switch, its lines, and what can be done with it. */
function Row({ id, name, agent, on, line, use, onSwitch, onRemove, children, more, onSignedOut }: { id: string; name: string; agent: boolean; on: boolean; line: string; use: ReactNode; onSwitch: (on: boolean) => Promise<void>; onRemove: () => Promise<void>; children: (close: () => void) => ReactNode; more?: ReactNode } & Out) {
  const [editing, setEditing] = useState(false);
  const [sure, setSure] = useState(false);
  const { busy, error, act } = useAct(onSignedOut);
  return (
    <li className="set-item skill-row" data-row={id}>
      <div className="set-item-main">
        <div className="style-row-head">
          <span className="style-row-name">{name}</span>
          {agent && <span className="set-pill">Written by the agent</span>}
          {!on && <span className="set-pill">Off</span>}
        </div>
        {editing ? (
          children(() => setEditing(false))
        ) : (
          <>
            <p className="style-row-text">{line}</p>
            <p className="skill-row-use">{use}</p>
          </>
        )}
        <Problem text={error} />
      </div>
      {!editing && (
        <div className="style-row-actions">
          <button type="button" className="button set-small" disabled={busy} aria-pressed={on} onClick={() => void act(() => onSwitch(!on), "It could not be changed.")}>
            {on ? "Switch off" : "Switch on"}
          </button>
          {sure ? (
            <>
              <button type="button" className="button set-small style-danger" disabled={busy} onClick={() => void act(onRemove, "It could not be removed.")}>
                Remove {name}
              </button>
              <button type="button" className="button set-small" disabled={busy} onClick={() => setSure(false)}>
                Keep it
              </button>
            </>
          ) : (
            <>
              <button type="button" className="button set-small" disabled={busy} onClick={() => setEditing(true)}>
                Edit
              </button>
              {more}
              <button type="button" className="button set-small" disabled={busy} onClick={() => setSure(true)}>
                Remove
              </button>
            </>
          )}
        </div>
      )}
    </li>
  );
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="field">
      <span className="field-label">{label}</span>
      {children}
    </label>
  );
}

function Buttons({ busy, ready, save, onCancel, error }: { busy: boolean; ready: boolean; save: string; onCancel?: () => void; error: string }) {
  return (
    <div className="set-row">
      <button type="submit" className="button button-primary" disabled={busy || !ready}>
        {save}
      </button>
      {onCancel && (
        <button type="button" className="button" disabled={busy} onClick={onCancel}>
          Cancel
        </button>
      )}
      <Problem text={error} />
    </div>
  );
}

function SkillForm({ initial, limits, onSave, onCancel, onSignedOut }: { initial?: Skill; limits: SkillList["limits"]; onSave: (s: SkillChange) => Promise<void>; onCancel?: () => void } & Out) {
  const [name, setName] = useState(initial?.name ?? "");
  const [when, setWhen] = useState(initial?.when ?? "");
  const [text, setText] = useState(initial?.instructions ?? "");
  const { busy, error, act } = useAct(onSignedOut);
  const file = isSkillFile(text); // a pasted SKILL.md brings its own name and line
  function submit(e: FormEvent) {
    e.preventDefault();
    void act(async () => {
      await onSave(file ? { markdown: text } : { name, when, instructions: text });
      if (!initial) {
        setName("");
        setWhen("");
        setText("");
      }
    }, "The skill could not be saved.");
  }
  return (
    <form className="set-stack style-form" onSubmit={submit}>
      {!file && (
        <>
          <Field label="Name">
            <input className="input" value={name} maxLength={limits.name_max_chars} disabled={busy} placeholder="Weekly shop" onChange={(e) => setName(e.target.value)} />
          </Field>
          <Field label="Use it when">
            <input className="input" value={when} maxLength={limits.when_max_chars} disabled={busy} placeholder="I ask for the weekly shop" onChange={(e) => setWhen(e.target.value)} />
          </Field>
        </>
      )}
      <Field label={file ? "A SKILL.md" : "How to do it, or paste a SKILL.md"}>
        <textarea className="input set-text" rows={8} value={text} disabled={busy} placeholder="The steps, what you want and what you do not." onChange={(e) => setText(e.target.value)} />
      </Field>
      <Buttons busy={busy} ready={text.trim() !== "" && (file || (name.trim() !== "" && when.trim() !== ""))} save={initial ? "Save" : "Add skill"} onCancel={onCancel} error={error} />
    </form>
  );
}

export function SkillSettings({ onSignedOut }: Out) {
  const now = Date.now();
  return (
    <Screen
      title="Skills"
      short="How you want a kind of work done."
      more={[
        "The agent sees each skill's name and when to use it, and reads the rest when that work comes up.",
        "Ask it in a chat to remember how something is done, and it writes the skill. You read it and approve it, when it is new and at every change.",
        "A skill lets nothing run that would ask you first.",
      ]}
      read={listSkills}
      onSignedOut={onSignedOut}
    >
      {(list, reload) => (
        <>
          <ul className="style-list set-card">
            {list.skills.length === 0 && <li className="set-empty">No skills yet.</li>}
            {list.skills.map((s) => (
              <Row
                key={s.id}
                id={s.id}
                name={s.name}
                agent={s.made_by === "agent"}
                on={s.on}
                line={s.when}
                use={skillUse(s, now)}
                onSwitch={async (on) => {
                  await changeSkill(s.id, { on });
                  await reload();
                }}
                onRemove={async () => {
                  await removeSkill(s.id);
                  await reload();
                }}
                more={s.before > 0 && <BackButton skill={s} reload={reload} onSignedOut={onSignedOut} />}
                onSignedOut={onSignedOut}
              >
                {(close) => (
                  <SkillForm
                    initial={s}
                    limits={list.limits}
                    onCancel={close}
                    onSignedOut={onSignedOut}
                    onSave={async (c) => {
                      await changeSkill(s.id, c);
                      await reload();
                      close();
                    }}
                  />
                )}
              </Row>
            ))}
          </ul>
          <h3 className="set-subheading">Add a skill</h3>
          <div className="set-card skill-new">
            <SkillForm
              limits={list.limits}
              onSignedOut={onSignedOut}
              onSave={async (c) => {
                await addSkill(c);
                await reload();
              }}
            />
          </div>
        </>
      )}
    </Screen>
  );
}

/** Puts back the words a skill had before its last change. */
function BackButton({ skill, reload, onSignedOut }: { skill: Skill; reload: () => Promise<void> } & Out) {
  const { busy, error, act } = useAct(onSignedOut);
  return (
    <>
      <button
        type="button"
        className="button set-small"
        disabled={busy}
        title="Put back the words it had before its last change"
        onClick={() =>
          void act(async () => {
            await skillBack(skill.id);
            await reload();
          }, "It could not be put back.")
        }
      >
        Put back
      </button>
      <Problem text={error} />
    </>
  );
}

function HookForm({ initial, tools, onSave, onCancel, onSignedOut }: { initial?: Hook; tools: { name: string; title: string }[]; onSave: (h: HookChange) => Promise<void>; onCancel?: () => void } & Out) {
  const [name, setName] = useState(initial?.name ?? "");
  const [kind, setKind] = useState(initial ? `${initial.does}-${initial.moment}` : "stop-before");
  const [tool, setTool] = useState(initial?.tool ?? "*");
  const [words, setWords] = useState((initial?.words ?? []).join("\n"));
  const [from, setFrom] = useState(initial?.from ?? "");
  const [to, setTo] = useState(initial?.to ?? "");
  const [say, setSay] = useState(initial?.say ?? "");
  const { busy, error, act } = useAct(onSignedOut);
  const [does, moment] = kind.split("-") as [Hook["does"], Hook["moment"]];
  function submit(e: FormEvent) {
    e.preventDefault();
    void act(async () => {
      await onSave({ name, does, moment, tool: tool.trim() || "*", words: wordsOf(words), from, to, say });
      if (!initial) {
        setName("");
        setWords("");
        setSay("");
        setFrom("");
        setTo("");
      }
    }, "The hook could not be saved.");
  }
  return (
    <form className="set-stack style-form" onSubmit={submit}>
      <Field label="Name">
        <input className="input" value={name} maxLength={80} disabled={busy} placeholder="No work mail at night" onChange={(e) => setName(e.target.value)} />
      </Field>
      <Field label="What it does">
        <select className="input" value={kind} disabled={busy} onChange={(e) => setKind(e.target.value)}>
          <option value="stop-before">Stop the tool</option>
          <option value="note-before">Add a note, whatever comes back</option>
          <option value="note-after">Add a note, by what comes back</option>
        </select>
      </Field>
      <Field label="Which tool">
        <input className="input" value={tool} list="hook-tools" disabled={busy} autoCapitalize="none" autoCorrect="off" spellCheck={false} placeholder="gmail_* or * for any" onChange={(e) => setTool(e.target.value)} />
      </Field>
      <datalist id="hook-tools">
        <option value="*">Any tool</option>
        {tools.map((t) => (
          <option key={t.name} value={t.name}>
            {t.title}
          </option>
        ))}
      </datalist>
      <Field label="Only when it holds (one on a line)">
        <textarea className="input set-text" rows={2} value={words} disabled={busy} placeholder="Leave empty for any use" onChange={(e) => setWords(e.target.value)} />
      </Field>
      <div className="hook-hours">
        <Field label="From">
          <input className="input" type="time" value={from} disabled={busy} onChange={(e) => setFrom(e.target.value)} />
        </Field>
        <Field label="To">
          <input className="input" type="time" value={to} disabled={busy} onChange={(e) => setTo(e.target.value)} />
        </Field>
      </div>
      <Field label={does === "stop" ? "Why, for the agent" : "The note"}>
        <input className="input" value={say} disabled={busy} placeholder={does === "stop" ? "Work can wait until morning." : "Check the date twice."} onChange={(e) => setSay(e.target.value)} />
      </Field>
      <Buttons busy={busy} ready={name.trim() !== "" && (does === "stop" || say.trim() !== "")} save={initial ? "Save" : "Add hook"} onCancel={onCancel} error={error} />
    </form>
  );
}

export function HookSettings({ onSignedOut }: Out) {
  const now = Date.now();
  const [tools, setTools] = useState<{ name: string; title: string }[]>([]);
  useEffect(() => {
    listToolPolicies().then(
      (t) => setTools(t.tools.map((x) => ({ name: x.name, title: x.title || x.name }))),
      () => {}, // the box takes a name typed by hand
    );
  }, []);
  return (
    <Screen<HookList>
      title="Hooks"
      short="Your own checks on what the agent does."
      more={[
        "A hook looks at a tool before it runs or after. It can stop it, or add a note the agent reads.",
        "It never allows anything: what asks you first still asks.",
        "Hooks hold in every chat, scheduled tasks included. You can ask for one in a chat, and you approve it before it is kept.",
      ]}
      read={listHooks}
      onSignedOut={onSignedOut}
    >
      {(list, reload) => (
        <>
          <ul className="style-list set-card">
            {list.hooks.length === 0 && <li className="set-empty">No hooks yet.</li>}
            {list.hooks.map((h) => (
              <Row
                key={h.id}
                id={h.id}
                name={h.name}
                agent={h.made_by === "agent"}
                on={h.on}
                line={h.says}
                use={h.last ? <Link to={`/chats/${h.last.chat_id}`}>{hookUse(h, now)}</Link> : hookUse(h, now)}
                onSwitch={async (on) => {
                  await changeHook(h.id, { on });
                  await reload();
                }}
                onRemove={async () => {
                  await removeHook(h.id);
                  await reload();
                }}
                onSignedOut={onSignedOut}
              >
                {(close) => (
                  <HookForm
                    initial={h}
                    tools={tools}
                    onCancel={close}
                    onSignedOut={onSignedOut}
                    onSave={async (c) => {
                      await changeHook(h.id, c);
                      await reload();
                      close();
                    }}
                  />
                )}
              </Row>
            ))}
          </ul>
          <h3 className="set-subheading">Add a hook</h3>
          <div className="set-card skill-new">
            <HookForm
              tools={tools}
              onSignedOut={onSignedOut}
              onSave={async (c) => {
                await addHook(c);
                await reload();
              }}
            />
          </div>
        </>
      )}
    </Screen>
  );
}
