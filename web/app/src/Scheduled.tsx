// The Scheduled screen (P8-03): every scheduled task, with how its last run
// went and when it runs next; the chosen one with Run now, Edit, Delete, a
// card when its latest run failed, its instructions, its details with the
// switch, and its runs, each run a chat; Pause scheduled runs, with a toast
// that has Undo and a line that stays; and the form that makes and changes
// one. The task and its form have the iPhone app's cards (decision 1101). docs/architecture/schedules.md has the server's
// side.

import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { Link, useLocation, useSearchParams } from "react-router";
import {
  ApiError,
  createSchedule,
  deleteSchedule,
  getSchedule,
  holdSchedules,
  listSchedules,
  listSettings,
  runScheduleNow,
  setScheduleEnabled,
  updateSchedule,
  type Schedule,
  type ScheduleReply,
  type ScheduleRun,
  type SchedulesReply,
} from "./api";
import { AgentsSwitch } from "./AgentsSwitch";
import { useChats } from "./chats";
import { Icon, type IconName } from "./Icon";
import { Info } from "./Info";
import { durationMs } from "./location";
import { ScheduleForm } from "./ScheduleForm";
import { loadSuggestions } from "./Suggestions";
import { WikiJobs } from "./WikiJobs";
import {
  capital,
  clocked,
  dayOf,
  dollars,
  failedBanners,
  failedStrip,
  googleReconnect,
  lastSaid,
  nextSays,
  open,
  pausedOne,
  pausedWords,
  pill,
  repeats,
  runLine,
  runTime,
  toastStays,
  when,
  why,
  zoneWords,
  type Tone,
} from "./schedules";
import "./scheduled.css";

/** How often a screen with a run under way looks again. */
const watchEvery = 2000;

/** How often the screen looks again when nothing is under way. */
const lookEvery = 30000;
function failure(e: unknown, fallback: string): string {
  if (e instanceof ApiError) {
    if (e.kind === "signed-out") return "You are signed out. Sign in, then try again.";
    if (e.said && e.status >= 400 && e.status < 500 && e.status !== 404) {
      const s = e.said.charAt(0).toUpperCase() + e.said.slice(1);
      return /[.!?]$/.test(s) ? s : `${s}.`;
    }
    if (e.kind === "not-ready") return "The server did not answer. Check that it is running.";
  }
  return fallback;
}

function Pill({ label, tone }: { label: string; tone: Tone }) {
  return <span className={`sched-pill is-${tone}`}>{label}</span>;
}

function Row({ s, chosen, onChoose }: { s: Schedule; chosen: boolean; onChoose: () => void }) {
  const last = lastSaid(s.last_run);
  let next = "";
  if (!s.enabled) next = "paused by you";
  else if (s.held) next = "held";
  else if (s.next) next = `next: ${clocked(when(s.next))}`;
  else if (s.recurrence.kind === "once") next = "its time has passed";
  return (
    <button type="button" className={chosen ? "sched-row is-chosen" : "sched-row"} aria-current={chosen ? "true" : undefined} onClick={onChoose}>
      <span className="sched-row-name">{s.name}</span>
      <span className="sched-row-says">{repeats(s.recurrence)}</span>
      <span className="sched-row-foot">
        {!s.enabled ? <Pill label="Paused" tone="idle" /> : last ? <Pill label={last.label} tone={last.tone} /> : <Pill label="Not run yet" tone="idle" />}
        <span className="sched-mono">{next}</span>
      </span>
    </button>
  );
}

/** One row of the Details card: an icon, its name, and what it says. */
function Fact({ icon, name, children }: { icon: IconName; name: string; children: ReactNode }) {
  return (
    <div className="sched-line">
      <Icon name={icon} />
      <span className="sched-line-name">{name}</span>
      <span className="sched-line-says">{children}</span>
    </div>
  );
}

/** The instructions, cut after a few lines when they are long. */
function Instructions({ words }: { words: string }) {
  const [all, setAll] = useState(false);
  const [long, setLong] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = box.current;
    if (el && !all) setLong(el.scrollHeight > el.clientHeight + 1);
  }, [words, all]);
  return (
    <div className="sched-card sched-prompt">
      <div ref={box} className={all ? "" : long ? "sched-cut is-long" : "sched-cut"}>
        {words}
      </div>
      {(long || all) && (
        <button type="button" className="sched-text-button" aria-expanded={all} onClick={() => setAll(!all)}>
          {all ? "Show less" : "Show more"}
        </button>
      )}
    </div>
  );
}

function RunRow({ r }: { r: ScheduleRun }) {
  const line = clocked(why(r));
  const tone = pill(r).tone;
  const says = (
    <>
      <span className="sched-run-text">
        <span className="sched-run-day">{capital(dayOf(runTime(r)))}</span>
        <span className="sched-run-line">{runLine(r)}</span>
        {line && <span className="sched-run-line">{line}</span>}
      </span>
      {(tone === "bad" || tone === "busy" || tone === "warn") && <span className={`sched-dot is-${tone}`} aria-hidden="true" />}
    </>
  );
  return (
    <li>
      {r.chat_id && r.status !== "gone" ? (
        <Link to={`/chats/${r.chat_id}`} className="sched-run" title={r.waiting ? "Answer" : "Open"}>
          {says}
        </Link>
      ) : (
        <div className="sched-run">{says}</div>
      )}
    </li>
  );
}

/** How many runs the page shows before View all. */
const runsShown = 5;

function Detail({
  reply,
  google,
  onChanged,
  onPaused,
  onEdit,
  onDeleted,
}: {
  reply: ScheduleReply;
  /** Where the person signs Google in again, while the server says its sign-in is gone. */
  google: string | null;
  onChanged: () => void;
  /** The task was paused by its switch: the screen shows a toast with Undo. */
  onPaused: (s: Schedule) => void;
  onEdit: () => void;
  onDeleted: () => void;
}) {
  const { schedule: s, runs } = reply;
  const { refresh: refreshChats } = useChats();
  const [busy, setBusy] = useState("");
  const [problem, setProblem] = useState("");
  const [confirming, setConfirming] = useState(false);
  const [all, setAll] = useState(false);
  const underWay = runs.some(open);

  async function act(what: string, f: () => Promise<unknown>, fallback: string) {
    setBusy(what);
    setProblem("");
    try {
      await f();
      onChanged();
    } catch (e) {
      setProblem(failure(e, fallback));
    }
    setBusy("");
  }

  function runNow() {
    void act(
      "run",
      async () => {
        await runScheduleNow(s.id);
        refreshChats();
      },
      "It did not start. Try again.",
    );
  }

  const strip = failedStrip(runs, google);

  return (
    <section className="sched-detail" aria-label={s.name}>
      <div className="sched-detail-head">
        <h2 className="sched-name">{s.name}</h2>
        <div className="sched-tools">
          <span className="sched-capsule">
            <button type="button" className="icon-button" aria-label={`Edit ${s.name}`} title="Edit" disabled={busy !== ""} onClick={onEdit}>
              <Icon name="pencil" />
            </button>
            <button type="button" className="icon-button" aria-label={`Delete ${s.name}`} title="Delete" disabled={busy !== ""} onClick={() => setConfirming(true)}>
              <Icon name="trash" />
            </button>
          </span>
          <button type="button" className="sched-big" disabled={busy !== "" || underWay} title={underWay ? "A run is under way" : undefined} onClick={runNow}>
            <Icon name="play" size={18} />
            {busy === "run" ? "Starting" : "Run now"}
          </button>
        </div>
      </div>
      {confirming && (
        <div className="sched-confirm" role="alertdialog" aria-label="Delete this scheduled task">
          <p>Delete “{s.name}”? Its runs' chats stay in your chats. A run under way goes on.</p>
          <div className="sched-actions">
            <button
              type="button"
              className="button button-danger-outline"
              disabled={busy !== ""}
              onClick={() =>
                void (async () => {
                  setBusy("delete");
                  try {
                    await deleteSchedule(s.id);
                    onDeleted();
                  } catch (e) {
                    setProblem(failure(e, "It was not deleted. Try again."));
                    setBusy("");
                  }
                })()
              }
            >
              Delete
            </button>
            <button type="button" className="button" onClick={() => setConfirming(false)}>
              Keep it
            </button>
          </div>
        </div>
      )}
      {problem && (
        <p className="form-error" role="alert">
          {problem}
        </p>
      )}
      {strip && (
        <div className="sched-card sched-strip" role="status">
          <span className="sched-dot is-bad" aria-hidden="true" />
          <span className="sched-strip-says">{strip.says}</span>
          {strip.reconnect && (
            <Link to={strip.reconnect} className="button">
              Reconnect Google
            </Link>
          )}
        </div>
      )}
      <div>
        <h3 className="sched-label">Instructions</h3>
        <Instructions key={s.id} words={s.prompt} />
      </div>
      <div>
        <h3 className="sched-label">Details</h3>
        <div className="sched-card">
          <Fact icon="scheduled" name="Active">
            <button
              type="button"
              role="switch"
              aria-checked={s.enabled}
              aria-label={s.enabled ? `${s.name} is on` : `${s.name} is paused`}
              className={s.enabled ? "set-switch is-on" : "set-switch"}
              disabled={busy !== ""}
              onClick={() =>
                void act(
                  "switch",
                  async () => {
                    await setScheduleEnabled(s.id, !s.enabled);
                    if (s.enabled) onPaused(s);
                  },
                  "It did not change. Try again.",
                )
              }
            >
              <span className="set-switch-knob" />
            </button>
          </Fact>
          <Fact icon="calendar" name="Next run">
            {nextSays(s)}
          </Fact>
          <Fact icon="repeat" name="Repeats">
            {repeats(s.recurrence)}
          </Fact>
          {s.model && (
            <Fact icon="layers" name="Model">
              {s.model}
            </Fact>
          )}
          {s.budget_usd !== undefined && (
            <Fact icon="usage" name="Budget">
              {dollars(Math.round(s.budget_usd * 1e6))} a run
            </Fact>
          )}
          {s.incognito && (
            <Fact icon="person" name="Incognito">
              On
            </Fact>
          )}
          <Link to="/settings/approvals" className="sched-line">
            <Icon name="forward" />
            <span className="sched-line-name">Permission</span>
            <span className="sched-line-says">
              Your approvals
              <Icon name="caret" size={16} />
            </span>
          </Link>
        </div>
        {s.held && <p className="quiet sched-small sched-under">Every scheduled run is paused.</p>}
      </div>
      <div>
        <div className="sched-history-head">
          <h3 className="sched-label">
            History{" "}
            <Info title="History" points={["Each run is a chat of its own.", "If Keystone was off when a run was due, it runs once when it is back, marked late."]} />
          </h3>
          {runs.length > runsShown && (
            <button type="button" className="sched-text-button" aria-expanded={all} onClick={() => setAll(!all)}>
              {all ? "Show less" : "View all"}
            </button>
          )}
        </div>
        {runs.length === 0 ? (
          <p className="quiet sched-small sched-under">No runs yet.</p>
        ) : (
          <ul className="sched-runs">
            {(all ? runs : runs.slice(0, runsShown)).map((r) => (
              <RunRow key={r.id} r={r} />
            ))}
          </ul>
        )}
      </div>
    </section>
  );
}

/** The toast after a pause: what was paused, and the Undo that resumes it. */
type Toast = { says: string; undo: () => void };

type Loaded<T> = { state: "loading" } | { state: "failed"; why: string } | { state: "ready"; data: T };

export function Scheduled() {
  const [params, setParams] = useSearchParams();
  const chosen = params.get("s") ?? "";
  // A task's "Make it scheduled" opens the form with its name and words (TaskActions.tsx).
  const draft = useLocation().state as { name?: string; prompt?: string; model?: string } | null;
  const [mode, setMode] = useState<"view" | "new" | "edit">(params.has("new") ? "new" : "view");
  const [list, setList] = useState<Loaded<SchedulesReply>>({ state: "loading" });
  const [detail, setDetail] = useState<ScheduleReply | null>(null);
  const [toastMs, setToastMs] = useState(0); // interface.scheduled_pause_toast; 0 until it is read: no toast
  const [toast, setToast] = useState<Toast | null>(null);
  const [google, setGoogle] = useState<string | null>(null);
  const [holding, setHolding] = useState(false);
  const [problem, setProblem] = useState("");
  const { refresh: refreshChats } = useChats();
  const live = useRef(true);

  const choose = useCallback(
    (id: string) => {
      setParams(id ? { s: id } : {}, { replace: true });
      setMode("view");
    },
    [setParams],
  );

  const refreshList = useCallback(async () => {
    try {
      const got = await listSchedules();
      if (live.current) setList({ state: "ready", data: got });
      return got;
    } catch (e) {
      if (live.current) setList({ state: "failed", why: failure(e, "The scheduled tasks could not be read.") });
      return null;
    }
  }, []);

  const refreshDetail = useCallback(async (id: string) => {
    if (!id) {
      setDetail(null);
      return;
    }
    try {
      const got = await getSchedule(id);
      if (live.current) setDetail(got);
    } catch (e) {
      if (live.current) {
        setDetail(null);
        if (!(e instanceof ApiError && e.kind === "missing")) setProblem(failure(e, "The scheduled task could not be read."));
      }
    }
  }, []);

  useEffect(() => {
    live.current = true;
    void refreshList();
    listSettings().then(
      ({ settings }) => {
        if (!live.current) return;
        const value = (key: string) => settings.find((x) => x.key === key)?.value;
        setToastMs(toastStays(durationMs(value("interface.scheduled_pause_toast") ?? "")));
      },
      () => {},
    );
    return () => {
      live.current = false;
    };
  }, [refreshList]);

  // The first schedule is chosen when none is, or the chosen one is gone.
  const schedules = list.state === "ready" ? list.data.schedules : [];
  useEffect(() => {
    if (list.state !== "ready" || mode === "new") return;
    if (schedules.length === 0) {
      if (chosen) choose("");
      return;
    }
    if (!schedules.some((s) => s.id === chosen)) choose(schedules[0].id);
  }, [list, schedules, chosen, choose, mode]);

  useEffect(() => {
    void refreshDetail(chosen);
  }, [chosen, refreshDetail]);

  // While a run is under way, the screen looks again until it ends.
  const watching = detail?.runs.some(open) || schedules.some((s) => s.last_run && open(s.last_run));
  useEffect(() => {
    if (!watching) return;
    const timer = window.setInterval(() => {
      void refreshList();
      void refreshDetail(chosen);
    }, watchEvery);
    return () => window.clearInterval(timer);
  }, [watching, chosen, refreshList, refreshDetail]);

  // When the soonest due time comes, the screen looks again, so a run that
  // starts shows; and every so often besides, for a change made elsewhere.
  const soonest = schedules.reduce((at, s) => {
    const t = s.next ? Date.parse(s.next) : NaN;
    return Number.isFinite(t) && (at === 0 || t < at) ? t : at;
  }, 0);
  useEffect(() => {
    const wait = soonest > 0 ? Math.min(Math.max(soonest - Date.now() + 3000, 1000), lookEvery) : lookEvery;
    const timer = window.setTimeout(() => {
      void refreshList();
      void refreshDetail(chosen);
    }, wait);
    return () => window.clearTimeout(timer);
  }, [soonest, chosen, list, refreshList, refreshDetail]);

  // The toast goes after its time; the line that stays takes its place.
  useEffect(() => {
    if (!toast) return;
    const timer = window.setTimeout(() => setToast(null), toastMs);
    return () => window.clearTimeout(timer);
  }, [toast, toastMs]);

  // When the chosen task's latest run failed, ask what the new chat screen
  // is told: whether Google's sign-in is gone, and where to mend it.
  // The same is asked when another task's latest run failed, for its banner.
  const latest = detail?.runs[0];
  const failed = [latest && latest.status === "failed" ? latest.id : "", ...schedules.map((s) => (s.last_run?.status === "failed" ? s.last_run.id : ""))]
    .filter((id) => id !== "")
    .join(",");
  useEffect(() => {
    if (!failed) return;
    let here = true;
    loadSuggestions().then(
      (got) => {
        if (here) setGoogle(googleReconnect(got));
      },
      () => {}, // without it the strip says the run's own reason
    );
    return () => {
      here = false;
    };
  }, [failed]);

  async function changed() {
    await Promise.all([refreshList(), refreshDetail(chosen)]);
    refreshChats();
  }

  async function hold(on: boolean) {
    setHolding(true);
    setProblem("");
    try {
      const got = await holdSchedules(on);
      setList({ state: "ready", data: got });
      setToast(on && got.paused && toastMs > 0 ? { says: pausedWords.toast, undo: () => void hold(false) } : null);
      await refreshDetail(chosen);
    } catch (e) {
      setProblem(failure(e, "The switch did not change. Try again."));
    }
    setHolding(false);
  }

  // One task paused by its switch: the toast says which, and Undo turns it on again.
  function pausedSchedule(s: Schedule) {
    if (toastMs <= 0) return;
    setToast({
      says: pausedOne(s.name),
      undo: () => {
        setToast(null);
        setScheduleEnabled(s.id, true).then(
          () => void changed(),
          (e: unknown) => setProblem(failure(e, `${s.name} was not turned on again. Try its switch.`)),
        );
      },
    });
  }

  async function runAgain(id: string) {
    setProblem("");
    try {
      await runScheduleNow(id);
      await changed();
    } catch (e) {
      setProblem(failure(e, "It did not start. Try again."));
    }
  }

  const banners = failedBanners(schedules, mode === "view" ? chosen : "", google);
  const paused = list.state === "ready" && list.data.paused;
  const zone = list.state === "ready" ? list.data.zone : undefined;
  const full = list.state === "ready" && list.data.schedules.length >= list.data.max;

  return (
    <div className={mode === "view" ? "sched" : "sched is-form"}>
      <header className="sched-head">
        <h1 className="page-title">Scheduled</h1>
        <div className="sched-actions">
          {list.state === "ready" && list.data.schedules.length > 0 && (
            <button type="button" className="button" disabled={holding} onClick={() => void hold(!paused)}>
              {paused ? pausedWords.resume : pausedWords.pause}
            </button>
          )}
          <button type="button" className="button button-primary" disabled={full} title={full ? "You have the most scheduled tasks one person may have" : undefined} onClick={() => setMode("new")}>
            <Icon name="plus" size={16} />
            New scheduled task
          </button>
        </div>
      </header>
      <AgentsSwitch onChange={() => void changed()} />
      {zone && (
        <p className="quiet sched-zone">
          Times are in {zoneWords(zone)}. <Link to="/settings/schedules">Change it in Settings</Link>, under Scheduled tasks.
          {zone.problem && <span className="sched-zone-problem"> {zone.problem}</span>}
        </p>
      )}
      {banners.map((b) => (
        <div key={b.id} className="sched-failed sched-banner">
          <p className="sched-failed-says" role="status">
            <svg className="ico" width="20" height="20" viewBox="0 0 24 24" aria-hidden="true">
              <circle cx="12" cy="12" r="8" />
              <path d="M12 8v5M12 16v.5" />
            </svg>
            <span>{b.says}</span>
          </p>
          <div className="sched-actions">
            {b.reconnect && (
              <Link to={b.reconnect} className="button button-primary">
                Reconnect Google
              </Link>
            )}
            <button type="button" className="button" onClick={() => void runAgain(b.id)}>
              Run again
            </button>
            <button type="button" className="button" onClick={() => choose(b.id)}>
              Show it
            </button>
          </div>
        </div>
      ))}
      {(toast || paused) && (
        <div className="sched-paused" role="status">
          {toast ? (
            <div className="sched-toast">
              <span>{toast.says}</span>
              <button type="button" className="sched-toast-undo" disabled={holding} onClick={toast.undo}>
                Undo
              </button>
            </div>
          ) : (
            <p className="sched-paused-line">
              {pausedWords.line}{" "}
              <button type="button" className="sched-paused-resume" disabled={holding} onClick={() => void hold(false)}>
                {pausedWords.resume}
              </button>
            </p>
          )}
        </div>
      )}
      {problem && (
        <p className="form-error sched-zone" role="alert">
          {problem}
        </p>
      )}
      {list.state === "loading" && (
        <p className="quiet sched-zone" aria-busy="true">
          Loading.
        </p>
      )}
      {list.state === "failed" && (
        <div className="sched-zone">
          <p className="quiet">{list.why}</p>
          <button type="button" className="button" onClick={() => void refreshList()}>
            <Icon name="retry" size={16} />
            Try again
          </button>
        </div>
      )}
      {list.state === "ready" && (
        <div className="sched-body">
          {schedules.length > 0 && (
            <section className="sched-list" aria-label="Scheduled tasks">
              {schedules.map((s) => (
                <Row key={s.id} s={s} chosen={mode !== "new" && s.id === chosen} onChoose={() => choose(s.id)} />
              ))}
            </section>
          )}
          <div className="sched-main">
            {schedules.length === 0 && mode === "view" && (
              <p className="quiet">
                No scheduled tasks yet. One sends a prompt at the times you choose, each time in a chat of its own.
              </p>
            )}
            {mode === "new" && (
              <ScheduleForm
                draft={draft ?? undefined}
                zoneLabel={zoneWords(zone)}
                save={createSchedule}
                onCancel={() => setMode("view")}
                onSaved={(s) => {
                  setMode("view");
                  void refreshList().then(() => choose(s.id));
                }}
              />
            )}
            {mode === "edit" && detail && (
              <ScheduleForm
                from={detail.schedule}
                zoneLabel={zoneWords(zone)}
                save={(body) => updateSchedule(detail.schedule.id, body)}
                onCancel={() => setMode("view")}
                onSaved={() => {
                  setMode("view");
                  void changed();
                }}
              />
            )}
            {mode === "view" && detail && (
              <Detail
                reply={detail}
                google={google}
                onChanged={() => void changed()}
                onPaused={pausedSchedule}
                onEdit={() => setMode("edit")}
                onDeleted={() => {
                  setDetail(null);
                  choose("");
                  void refreshList();
                }}
              />
            )}
          </div>
        </div>
      )}
      {list.state === "ready" && <WikiJobs onChange={() => void changed()} />}
    </div>
  );
}
