// The form that makes or changes a scheduled task (P8-03): its name, its
// prompt, how often and when, the model its runs use, and incognito. The
// server checks every field again and says what it refused.

import { useState, type FormEvent } from "react";
import { Link } from "react-router";
import { ModelSelect } from "./ModelSelect";
import { ApiError, type Recurrence, type Schedule, type ScheduleBody } from "./api";
import { Icon } from "./Icon";
import { Info } from "./Info";
import { dayNames, ordinal, repeats } from "./schedules";

type Kind = Recurrence["kind"];

const kinds: { kind: Kind; label: string }[] = [
  { kind: "once", label: "Once" },
  { kind: "hourly", label: "Hourly" },
  { kind: "daily", label: "Daily" },
  { kind: "weekdays", label: "Weekdays" },
  { kind: "weekly", label: "Weekly" },
  { kind: "monthly", label: "Monthly" },
];

function today(): string {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

/** What a refused save is told to the person as. */
function refusal(e: unknown): string {
  if (e instanceof ApiError) {
    if (e.kind === "signed-out") return "You are signed out. Sign in, then save again.";
    if (e.said && e.status >= 400 && e.status < 500) {
      const s = e.said.replace(/^the schedule is refused: /, "");
      const words = s.charAt(0).toUpperCase() + s.slice(1);
      return /[.!?]$/.test(words) ? words : `${words}.`;
    }
    if (e.kind === "not-ready") return "The server did not answer. Check that it is running.";
  }
  return "It was not saved. Try again.";
}

export function ScheduleForm({
  from,
  draft,
  zoneLabel,
  onSaved,
  onCancel,
  save,
}: {
  /** The schedule being changed, or nothing for a new one. */
  from?: Schedule;
  /** What a new one starts with, from a task that is made a scheduled task. */
  draft?: { name?: string; prompt?: string; model?: string };
  zoneLabel: string;
  onSaved: (s: Schedule) => void;
  onCancel: () => void;
  save: (body: ScheduleBody) => Promise<Schedule>;
}) {
  const r = from?.recurrence;
  const [name, setName] = useState(from?.name ?? draft?.name ?? "");
  const [prompt, setPrompt] = useState(from?.prompt ?? draft?.prompt ?? "");
  const [kind, setKind] = useState<Kind>(r?.kind ?? "daily");
  const [time, setTime] = useState(r?.time ?? "09:00");
  const [minute, setMinute] = useState(String(r?.minute ?? 0));
  const [days, setDays] = useState<string[]>(r?.days ?? ["mon"]);
  const [day, setDay] = useState(String(r?.day ?? new Date().getDate()));
  const [date, setDate] = useState(r?.date ?? today());
  const [model, setModel] = useState(from?.model ?? draft?.model ?? "");
  const [incognito, setIncognito] = useState(from?.incognito ?? false);
  // Each run's budget in dollars (P8-05); empty is the person's agents.schedule_budget_usd.
  const [budget, setBudget] = useState(from?.budget_usd !== undefined ? String(from.budget_usd) : "");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");

  function toggleDay(key: string) {
    setDays((d) => (d.includes(key) ? d.filter((x) => x !== key) : [...d, key]));
  }

  // How often, with the fields its kind has and no others.
  const recurrence: Recurrence = { kind };
  if (kind === "hourly") recurrence.minute = Number(minute) || 0;
  else recurrence.time = time;
  if (kind === "weekly") recurrence.days = dayNames.map((d) => d.key).filter((k) => days.includes(k));
  if (kind === "monthly") recurrence.day = Number(day) || 0;
  if (kind === "once") recurrence.date = date;

  // Save waits for a name, instructions and, for a task being changed, a change.
  const now = JSON.stringify([name, prompt, recurrence, model, incognito, budget]);
  const [before] = useState(now);
  const canSave = name.trim() !== "" && prompt.trim() !== "" && (!from || now !== before);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setProblem("");
    const body: ScheduleBody = { name, prompt, recurrence, incognito };
    if (model) body.model = model;
    if (budget.trim() !== "") {
      const usd = Number(budget);
      if (!Number.isFinite(usd) || usd < 0) {
        setProblem("A budget is a number of US dollars, 0 or more, or empty for your budget for scheduled runs.");
        return;
      }
      body.budget_usd = usd;
    }
    setBusy(true);
    try {
      onSaved(await save(body));
    } catch (err) {
      setProblem(refusal(err));
      setBusy(false);
    }
  }

  return (
    <form className="sched-form" onSubmit={(e) => void submit(e)} aria-label={from ? `Change ${from.name}` : "New scheduled task"}>
      <h2 className="sched-name">{from ? "Edit scheduled task" : "New scheduled task"}</h2>
      <label>
        <span className="sched-label">Name</span>
        <input className="sched-card sched-type" value={name} onChange={(e) => setName(e.target.value)} placeholder="Scheduled task name" required />
      </label>
      <label>
        <span className="sched-label">Instructions</span>
        <textarea
          className="sched-card sched-type sched-prompt-input"
          value={prompt}
          onChange={(e) => setPrompt(e.target.value)}
          rows={5}
          placeholder="What should Keystone do each time this runs?"
          required
        />
      </label>
      <div className="sched-card">
        <ModelSelect value={model} onChange={setModel} none="Default" asRow />
        <div className="sched-line">
          <span className="sched-line-name">Permission</span>
          <span className="sched-line-says">
            Your approvals
            <Info
              title="Permission"
              points={["A run follows the same approvals as your chats.", <Link key="to" to="/settings/approvals">Change what each tool may do</Link>]}
            />
          </span>
        </div>
      </div>
      <div>
        <span className="sched-label">Schedule</span>
        <div className="sched-card">
          <div className="sched-line" role="status">
            <Icon name="scheduled" />
            <span className="sched-line-name">{repeats(recurrence)}</span>
          </div>
          <label className="sched-line">
            <span className="sched-line-name quiet">Repeats</span>
            <select className="sched-pick" value={kind} onChange={(e) => setKind(e.target.value as Kind)}>
              {kinds.map((k) => (
                <option key={k.kind} value={k.kind}>
                  {k.label}
                </option>
              ))}
            </select>
          </label>
          {kind === "weekly" && (
            <div className="sched-days" role="group" aria-label="Days">
              {dayNames.map((d) => (
                <button
                  key={d.key}
                  type="button"
                  className={days.includes(d.key) ? "sched-day is-on" : "sched-day"}
                  aria-pressed={days.includes(d.key)}
                  onClick={() => toggleDay(d.key)}
                >
                  {d.short}
                </button>
              ))}
            </div>
          )}
          {kind === "monthly" && (
            <label className="sched-line">
              <span className="sched-line-name quiet">Day of the month</span>
              <select className="sched-pick" value={day} onChange={(e) => setDay(e.target.value)}>
                {Array.from({ length: 31 }, (_, i) => (
                  <option key={i} value={i + 1}>
                    {ordinal(i + 1)}
                  </option>
                ))}
              </select>
            </label>
          )}
          {kind === "once" && (
            <label className="sched-line">
              <span className="sched-line-name quiet">Date</span>
              <input className="sched-pick" type="date" value={date} onChange={(e) => setDate(e.target.value)} required />
            </label>
          )}
          {kind === "hourly" ? (
            <label className="sched-line">
              <span className="sched-line-name quiet">Minutes past the hour</span>
              <input className="sched-pick" type="number" min={0} max={59} value={minute} onChange={(e) => setMinute(e.target.value)} />
            </label>
          ) : (
            <label className="sched-line">
              <span className="sched-line-name quiet">Time</span>
              <input className="sched-pick" type="time" value={time} onChange={(e) => setTime(e.target.value)} required />
            </label>
          )}
        </div>
        <p className="quiet sched-small sched-under">
          Times are in {zoneLabel}.{kind === "monthly" && Number(day) > 28 && " A shorter month runs it on its last day."}
        </p>
      </div>
      <details className="sched-card sched-more" open={incognito || budget !== "" || undefined}>
        <summary className="sched-line">
          <Icon name="settings" />
          <span className="sched-line-name">More options</span>
          <Icon name="chevron" />
        </summary>
        <div className="sched-line">
          <label className="sched-line-name" htmlFor="sched-budget">
            Budget for each run, in dollars
          </label>
          <span className="sched-line-says">
            <input id="sched-budget" className="sched-pick" type="number" min={0} step="0.01" inputMode="decimal" value={budget} onChange={(e) => setBudget(e.target.value)} placeholder="Yours" />
            <Info title="Budget" points={["Empty uses your budget for scheduled runs.", "At the budget, a run goes on with a local model or stops and says so."]} />
          </span>
        </div>
        <div className="sched-line">
          <span className="sched-line-name">Incognito</span>
          <span className="sched-line-says">
            <button type="button" role="switch" aria-checked={incognito} aria-label="Incognito" className={incognito ? "set-switch is-on" : "set-switch"} onClick={() => setIncognito(!incognito)}>
              <span className="set-switch-knob" />
            </button>
            <Info title="Incognito" points={["No memory is kept.", "Each run's chat is deleted once you leave it or it sits idle."]} />
          </span>
        </div>
      </details>
      {problem && (
        <p className="form-error" role="alert">
          {problem}
        </p>
      )}
      <div className="sched-actions">
        <button type="submit" className="sched-big" disabled={busy || !canSave}>
          {busy ? "Saving" : from ? "Save" : "Create"}
        </button>
        <button type="button" className="sched-big is-quiet" onClick={onCancel} disabled={busy}>
          Cancel
        </button>
      </div>
    </form>
  );
}
