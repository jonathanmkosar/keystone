// The Skills page (P26), a place of the side menu since decision 1098: what
// the person's skills and hooks are, a search across both, and their forms.
// A skill is how the person wants a kind of work done, and may name the
// model it is done on; a hook is their own check on a tool call. There is
// no mockup, so it is drawn like Styles and is provisional.

import { useCallback, useEffect, useState, type FormEvent, type ReactNode } from "react";
import { Link, NavLink } from "react-router";
import { ApiError, listModels, listToolPolicies } from "./api";
import { FixesTab } from "./Fixes";
import { Icon } from "./Icon";
import { Brief, Info } from "./Info"; // a short line, the rest behind an i (decision 1089)
import { ModelSelect } from "./ModelSelect";
import {
  addHook,
  addSkill,
  changeHook,
  changeSkill,
  declineOffer,
  listHooks,
  listSkills,
  removeHook,
  removeSkill,
  saveOffer,
  skillBack,
  type Hook,
  type HookChange,
  type HookList,
  type Skill,
  type SkillChange,
  type SkillList,
  type SkillOffer,
} from "./skillCalls";
import { ago, findHooks, findSkills, hookUse, isSkillFile, skillModel, skillUse, wordsOf } from "./skillWords";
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

function SkillForm({ initial, limits, onSave, onCancel, onSignedOut }: { initial?: Pick<Skill, "name" | "when" | "instructions" | "model">; limits: SkillList["limits"]; onSave: (s: SkillChange) => Promise<void>; onCancel?: () => void } & Out) {
  const [name, setName] = useState(initial?.name ?? "");
  const [when, setWhen] = useState(initial?.when ?? "");
  const [text, setText] = useState(initial?.instructions ?? "");
  const [model, setModel] = useState(initial?.model ?? "");
  const { busy, error, act } = useAct(onSignedOut);
  const file = isSkillFile(text); // a pasted SKILL.md brings its own name and line
  function submit(e: FormEvent) {
    e.preventDefault();
    void act(async () => {
      await onSave({ ...(file ? { markdown: text } : { name, when, instructions: text }), model });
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
      <ModelSelect label="Preferred model" none="The chat's own" value={model} onChange={setModel} disabled={busy} />
      <Buttons busy={busy} ready={text.trim() !== "" && (file || (name.trim() !== "" && when.trim() !== ""))} save={initial ? "Save" : "Add skill"} onCancel={onCancel} error={error} />
    </form>
  );
}

/** Skills written from a job the person asked for again (P26-03). Each is kept only on their yes. */
function OfferRows({ offers, limits, reload, onSignedOut }: { offers: SkillOffer[]; limits: SkillList["limits"]; reload: () => Promise<void> } & Out) {
  return (
    <ul className="style-list set-card" aria-label="Skills you may want">
      {offers.map((o) => (
        <OfferRow key={o.id} offer={o} limits={limits} reload={reload} onSignedOut={onSignedOut} />
      ))}
    </ul>
  );
}

function OfferRow({ offer, limits, reload, onSignedOut }: { offer: SkillOffer; limits: SkillList["limits"]; reload: () => Promise<void> } & Out) {
  const [editing, setEditing] = useState(false);
  const { busy, error, act } = useAct(onSignedOut);
  const now = Date.now();
  return (
    <li className="set-item skill-row">
      <div className="set-item-main">
        <div className="style-row-head">
          <span className="style-row-name">{offer.name}</span>
          <span className="set-pill">You asked {offer.asked.length === 2 ? "twice" : `${offer.asked.length} times`}</span>
          <Info
            title="Save this as a skill?"
            points={["A private model wrote it from what you typed and which tools were used. It was not shown what the tools found.", "Saved, I follow it each time that job comes up. You can change it or remove it.", "Say no and the same job is not offered again.", "Settings, under Tools, turns this off."]}
          />
        </div>
        {editing ? (
          <SkillForm
            initial={offer}
            limits={limits}
            onCancel={() => setEditing(false)}
            onSignedOut={onSignedOut}
            onSave={async (c) => {
              await saveOffer(offer.id, c);
              await reload();
            }}
          />
        ) : (
          <>
            <p className="style-row-text">{offer.when}</p>
            <p className="skill-offer-text">{offer.instructions}</p>
            <p className="skill-row-use">
              From{" "}
              {offer.asked.map((a, i) => (
                <span key={a.turn_id}>
                  {i > 0 && ", "}
                  <Link className="today-link" to={`/chats/${a.chat_id}`} title={a.said}>
                    {ago(a.at, now)}
                  </Link>
                </span>
              ))}
            </p>
          </>
        )}
        <Problem text={error} />
      </div>
      {!editing && (
        <div className="style-row-actions">
          <button
            type="button"
            className="button button-primary set-small"
            disabled={busy}
            onClick={() =>
              void act(async () => {
                await saveOffer(offer.id, {});
                await reload();
              }, "It could not be saved.")
            }
          >
            Save skill
          </button>
          <button type="button" className="button set-small" disabled={busy} onClick={() => setEditing(true)}>
            Change it first
          </button>
          <button
            type="button"
            className="button set-small"
            disabled={busy}
            onClick={() =>
              void act(async () => {
                await declineOffer(offer.id);
                await reload();
              }, "It could not be answered.")
            }
          >
            No thanks
          </button>
        </div>
      )}
    </li>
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

type Lists = { skills: SkillList; hooks: HookList };
type Named = { name: string; label: string };

function SkillRows({ list, skills, models, reload, onSignedOut }: { list: SkillList; skills: Skill[]; models: Named[] | undefined; reload: () => Promise<void> } & Out) {
  const now = Date.now();
  return (
    <ul className="style-list set-card" aria-label="Skills">
      {skills.map((s) => (
        <Row
          key={s.id}
          id={s.id}
          name={s.name}
          agent={s.made_by === "agent"}
          on={s.on}
          line={s.when}
          use={[skillModel(s.model, models), skillUse(s, now)].filter(Boolean).join(" · ")}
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
  );
}

function HookRows({ hooks, tools, reload, onSignedOut }: { hooks: Hook[]; tools: { name: string; title: string }[]; reload: () => Promise<void> } & Out) {
  const now = Date.now();
  return (
    <ul className="style-list set-card" aria-label="Hooks">
      {hooks.map((h) => (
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
  );
}

const about = {
  skills: {
    short: "How you want a kind of work done.",
    more: [
      "The agent sees each skill's name and when to use it, and reads the rest when that work comes up.",
      "Ask it in a chat to remember how something is done, and it writes the skill. You read it and approve it, when it is new and at every change.",
      "Ask for the same job again and I write it up as a skill, for you to keep or not.",
      "A skill may have a preferred model. Its work is done on that one, and on the chat's own when it is not there or does not answer.",
      "A skill lets nothing run that would ask you first.",
    ],
  },
  hooks: {
    short: "Your own checks on what the agent does.",
    more: [
      "A hook looks at a tool before it runs or after. It can stop it, or add a note the agent reads.",
      "It never allows anything: what asks you first still asks.",
      "Hooks hold in every chat, scheduled tasks included. You can ask for one in a chat, and you approve it before it is kept.",
    ],
  },
  fixes: {
    short: "What went wrong, and what would stop it.",
    more: [
      "I note when you press Not right, take something back, say no to a step, when I go round in circles and when a tool keeps failing.",
      "A private model looks for the cause. Nothing about it goes to a hosted model that is not trusted.",
      "A fact you corrected in your own words is put right by itself, and told under the reply with Undo.",
      "A change to a skill is tried first, and waits here for your yes. So does a setting.",
      "A fix never changes what asks you first, or what may be spent.",
    ],
  },
};

/** The page: one of the two lists with its form, or what a search found in both. */
export function SkillsPage({ tab, onSignedOut }: { tab: "skills" | "hooks" | "fixes" } & Out) {
  const [lists, setLists] = useState<Lists>();
  const [failed, setFailed] = useState(false);
  const [query, setQuery] = useState("");
  const [adding, setAdding] = useState(false);
  const [tools, setTools] = useState<{ name: string; title: string }[]>([]);
  const [models, setModels] = useState<Named[]>();
  const load = useCallback(async () => {
    try {
      const [skills, hooks] = await Promise.all([listSkills(), listHooks()]);
      setLists({ skills, hooks });
      setFailed(false);
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setFailed(true);
    }
  }, [onSignedOut]);
  useEffect(() => void load(), [load]);
  useEffect(() => setAdding(false), [tab]);
  useEffect(() => {
    listToolPolicies().then(
      (t) => setTools(t.tools.map((x) => ({ name: x.name, title: x.title || x.name }))),
      () => {}, // the box takes a name typed by hand
    );
    listModels().then(
      (r) => setModels(r.models.filter((m) => !m.problem).map((m) => ({ name: m.entry.name, label: m.entry.label || m.entry.name }))),
      () => {}, // a skill's model is then shown by its name
    );
  }, []);

  const searching = query.trim() !== "";
  const skills = lists ? findSkills(lists.skills.skills, query, models) : [];
  const hooks = lists ? findHooks(lists.hooks.hooks, query) : [];
  const word = tab === "skills" ? "skill" : "hook";
  const mine = tab === "skills" ? skills.length : hooks.length;
  return (
    <div className="skills-page">
      <header className="skills-head">
        <h1 className="page-title">Skills</h1>
        {!searching && lists && tab !== "fixes" && (
          <button type="button" className="button button-primary" aria-expanded={adding} onClick={() => setAdding(!adding)}>
            <Icon name={adding ? "close" : "plus"} size={16} />
            {adding ? "Close" : `New ${word}`}
          </button>
        )}
      </header>
      <div className="set-search" role="search">
        <Icon name="search" size={18} />
        <input
          type="search"
          className="input"
          placeholder="Search skills and hooks"
          aria-label="Search skills and hooks"
          value={query}
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Escape") setQuery("");
          }}
        />
        {query !== "" && (
          <button type="button" className="set-search-clear" aria-label="Clear the search" onClick={() => setQuery("")}>
            <Icon name="close" size={16} />
          </button>
        )}
      </div>
      {!lists ? (
        failed ? (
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
        )
      ) : searching ? (
        <>
          {skills.length > 0 && (
            <section className="skills-found">
              <h2 className="set-subheading">Skills</h2>
              <SkillRows list={lists.skills} skills={skills} models={models} reload={load} onSignedOut={onSignedOut} />
            </section>
          )}
          {hooks.length > 0 && (
            <section className="skills-found">
              <h2 className="set-subheading">Hooks</h2>
              <HookRows hooks={hooks} tools={tools} reload={load} onSignedOut={onSignedOut} />
            </section>
          )}
          {skills.length + hooks.length === 0 && (
            <p className="quiet" role="status">
              Nothing matches.
            </p>
          )}
        </>
      ) : (
        <>
          <nav className="sx-show skills-tabs" aria-label="Skills, hooks or fixes">
            <NavLink to="/skills" end className={({ isActive }) => (isActive ? "sx-show-b is-on" : "sx-show-b")}>
              Skills ({lists.skills.skills.length})
            </NavLink>
            <NavLink to="/skills/hooks" className={({ isActive }) => (isActive ? "sx-show-b is-on" : "sx-show-b")}>
              Hooks ({lists.hooks.hooks.length})
            </NavLink>
            <NavLink to="/skills/fixes" className={({ isActive }) => (isActive ? "sx-show-b is-on" : "sx-show-b")}>
              Fixes
            </NavLink>
          </nav>
          <Brief title={tab === "skills" ? "Skills" : tab === "hooks" ? "Hooks" : "Fixes"} short={about[tab].short} more={about[tab].more} />
          {adding && (
            <div className="set-card skill-new">
              {tab === "skills" ? (
                <SkillForm
                  limits={lists.skills.limits}
                  onSignedOut={onSignedOut}
                  onSave={async (c) => {
                    await addSkill(c);
                    await load();
                    setAdding(false);
                  }}
                />
              ) : (
                <HookForm
                  tools={tools}
                  onSignedOut={onSignedOut}
                  onSave={async (c) => {
                    await addHook(c);
                    await load();
                    setAdding(false);
                  }}
                />
              )}
            </div>
          )}
          {tab === "skills" && !!lists.skills.offers?.length && <OfferRows offers={lists.skills.offers} limits={lists.skills.limits} reload={load} onSignedOut={onSignedOut} />}
          {tab === "fixes" ? (
            <FixesTab onChanged={() => void load()} onSignedOut={onSignedOut} />
          ) : mine === 0 ? (
            <div className="set-card set-empty">{tab === "skills" ? "No skills yet." : "No hooks yet."}</div>
          ) : tab === "skills" ? (
            <SkillRows list={lists.skills} skills={skills} models={models} reload={load} onSignedOut={onSignedOut} />
          ) : (
            <HookRows hooks={hooks} tools={tools} reload={load} onSignedOut={onSignedOut} />
          )}
        </>
      )}
    </div>
  );
}
