// The wiki upkeep jobs (P8-06), one folded row of the Scheduled screen,
// closed until it is opened: how many jobs there are and how many cannot
// run; open, a sentence and Connect Waymarks while jobs wait on a Waymarks
// token, which shows the one-step setup (P8-11), and a row for each job:
// its name, its schedule, and either why it cannot run or its switch.
// Details, on each row, has what the row leaves out: where the job works
// and as whom, its model and budget, its grant and secret, its last and
// next run, what Keystone wrote for it, and Run now. From the owner's
// canvas board ScheduledStates (decision 1013), in the tokens.
// docs/architecture/wiki-jobs.md has the server's side.

import { useCallback, useEffect, useId, useState } from "react";
import { Link, useSearchParams } from "react-router";
import { ApiError, call } from "./api";
import { Icon } from "./Icon";
import { Brief } from "./Info"; // a short line, the rest behind an i (decision 1089)
import { lastSaid, open, plainTimes, when, whenAt } from "./schedules";
import { connectWords, foldWords, jobFacts, jobState, needsSetup, searchWaits, searchWords, written, type SearchState, type WikiJob } from "./wikiJobWords";
import { readTokens } from "./WaymarksNotice";
import { refusedFold, refusedSetupWords, refusedTokens, refusedWords, type TokenState, type Tokens } from "./waymarksTokens";
import "./wiki-jobs.css";

const base = "/api/v1/wiki-jobs";

type Listed = { jobs: WikiJob[]; search?: SearchState };

async function listJobs(): Promise<Listed> {
  const got = (await call("GET", base)) as { jobs?: WikiJob[]; search?: SearchState } | undefined;
  if (!got || !Array.isArray(got.jobs)) throw new ApiError("not-ready", 200);
  return { jobs: got.jobs, search: got.search };
}

function failure(e: unknown, fallback: string): string {
  if (e instanceof ApiError) {
    if (e.kind === "signed-out") return "You are signed out. Sign in, then try again.";
    if (e.said && e.status >= 400 && e.status < 500) {
      const s = e.said.charAt(0).toUpperCase() + e.said.slice(1);
      return /[.!?]$/.test(s) ? s : `${s}.`;
    }
  }
  return fallback;
}

function Job({ j, onChanged }: { j: WikiJob; onChanged: () => void }) {
  const [busy, setBusy] = useState("");
  const [problem, setProblem] = useState("");
  const [more, setMore] = useState(false);
  const details = useId();
  const s = jobState(j);
  const last = lastSaid(j.last_run);
  const underWay = j.last_run ? open(j.last_run) : false;

  async function act(what: string, path: string, fallback: string) {
    setBusy(what);
    setProblem("");
    try {
      await call("POST", `${base}/${j.name}/${path}`);
      onChanged();
    } catch (e) {
      setProblem(failure(e, fallback));
    }
    setBusy("");
  }

  let next = "";
  if (j.problem) next = "";
  else if (!j.on) next = "Off: it runs only when you run it now.";
  else if (j.held) next = "Held, with every schedule.";
  else if (j.next) next = `Next run ${whenAt(j.next)}.`;

  // The switch stands in the row while the job can run; a job that cannot
  // keeps it behind Details, so one that is on can still be turned off.
  const theSwitch = (
    <button
      type="button"
      role="switch"
      aria-checked={j.on}
      aria-label={j.on ? `${j.title} is on` : `${j.title} is off`}
      className={j.on ? "set-switch is-on" : "set-switch"}
      disabled={busy !== ""}
      onClick={() => void act("switch", j.on ? "off" : "on", "It did not change. Try again.")}
    >
      <span className="set-switch-knob" />
      <span className="set-switch-text">{s.kind === "switch" ? s.says : j.on ? "On" : "Off"}</span>
    </button>
  );

  return (
    <li className="wiki-job">
      <div className="wiki-job-row">
        <span className="wiki-job-title">{j.title}</span>
        <span className="wiki-job-when">{plainTimes(j.says ?? j.when)}</span>
        <span className="wiki-job-state">{s.kind === "switch" ? theSwitch : <span className="wiki-job-cannot">{s.says}</span>}</span>
        <button type="button" className="wiki-job-more" aria-expanded={more} aria-controls={details} aria-label={`Details of ${j.title}`} onClick={() => setMore(!more)}>
          Details
        </button>
      </div>
      <div className="wiki-job-details" id={details} hidden={!more}>
        {j.problem && (
          <p className="wiki-job-problem">
            It cannot run: {j.problem}.{" "}
            {needsSetup(j) && (
              <>
                Connect Waymarks, above, sets it up. By hand, make its principal in Waymarks with the grant <code>{j.grant}</code> and store its token as <code>{j.secret}</code>: docs/runbooks/wiki-jobs.md.
              </>
            )}
          </p>
        )}
        <dl className="wiki-job-facts">
          {jobFacts(j).map(([label, value]) => (
            <div key={label}>
              <dt>{label}</dt>
              <dd>{value}</dd>
            </div>
          ))}
        </dl>
        {(next || last || j.last_written) && (
          <p className="wiki-job-line quiet">
            {last && j.last_run && (
              <>
                Last run {when(j.last_run.started)}: <span className={`sched-pill is-${last.tone}`}>{last.label}</span>{" "}
                {j.last_run.chat_id && j.last_run.status !== "gone" && (
                  <Link to={`/chats/${j.last_run.chat_id}`} className="sched-open">
                    Open
                  </Link>
                )}{" "}
              </>
            )}
            {written(j)} {next}
          </p>
        )}
        <div className="wiki-job-tools">
          {s.kind !== "switch" && theSwitch}
          <button
            type="button"
            className="button"
            disabled={busy !== "" || underWay || Boolean(j.problem)}
            title={j.problem ? "It cannot run yet" : underWay ? "A run is under way" : undefined}
            onClick={() => void act("run", "run", "It did not start. Try again.")}
          >
            {busy === "run" ? "Starting" : "Run now"}
          </button>
        </div>
      </div>
      {problem && (
        <p className="form-error" role="alert">
          {problem}
        </p>
      )}
    </li>
  );
}

type SetupJob = { name: string; title: string; principal: string; made: boolean; stored: boolean; said: string; problem?: string };
/** What the setup did for search by meaning (decision 1017). */
type SetupSearch = { model?: string; size?: number; stored: boolean; said: string; problem?: string };
type SetupDone = { roles: SetupJob[]; jobs: SetupJob[]; search?: SetupSearch };

/**
 * Setting the Waymarks jobs up in one step (P8-11): the person pastes an
 * administrator's Waymarks token once, and Keystone makes each job's agent,
 * issues its token and keeps it. The token typed here is sent with that one
 * call and is cleared from the page whatever the answer. Connect Waymarks
 * shows it; what it sends and where is as it was built (decision 1009).
 * The same step connects search by meaning (decision 1017), so it is also
 * shown when every job has its token and search by meaning has none. And
 * it issues a new token for each one Waymarks refuses (decision 1018), the
 * knowledge store's reader and intake among them, so it is shown for those.
 */
function Setup({ waiting, search, refused, onDone }: { waiting: WikiJob[]; search: boolean; refused: TokenState[]; onDone: () => void }) {
  const [token, setToken] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const [done, setDone] = useState<SetupDone | null>(null);

  async function run() {
    setBusy(true);
    setProblem("");
    const sent = token;
    setToken("");
    try {
      const got = (await call("POST", `${base}/setup`, { admin_token: sent.trim() })) as { roles?: SetupJob[]; jobs?: SetupJob[]; search?: SetupSearch } | undefined;
      setDone({ roles: Array.isArray(got?.roles) ? got.roles : [], jobs: Array.isArray(got?.jobs) ? got.jobs : [], search: got?.search });
      onDone();
    } catch (e) {
      setProblem(failure(e, "Nothing was set up. Check that Waymarks is running, then try again."));
    }
    setBusy(false);
  }

  const jobsWait = waiting.length > 0;
  const again = refused.length > 0;
  return (
    <div className="wiki-setup">
      {(jobsWait || search || again) && (
        <>
          <p className="wiki-setup-title">{again ? "Connect Waymarks again" : jobsWait ? "Set the Waymarks jobs up" : "Connect search by meaning"}</p>
          <p className="wiki-setup-words">
            {again && <>{refusedSetupWords(refused)} </>}
            {jobsWait && (
              <>
                {waiting.length === 1 ? "One job has" : `${waiting.length} jobs have`} no Waymarks token of {waiting.length === 1 ? "its" : "their"} own yet. Paste an administrator's Waymarks token, and Keystone makes each job's agent in Waymarks with its grant, issues its token and keeps it in your vault.{" "}
              </>
            )}
            {search && (
              <>
                {jobsWait || again ? "The same step connects search by meaning:" : "Paste an administrator's Waymarks token, and"} Keystone tells Waymarks which embedding model makes your pages' vectors, makes the embedder's agent there, and keeps its token in your vault.{" "}
              </>
            )}
            The token you paste is used for this once and is not kept. To get one: in Waymarks, Admin, People and agents, open your own name and issue a token.
          </p>
          <form
            className="wiki-setup-form"
            onSubmit={(e) => {
              e.preventDefault();
              if (token.trim() && !busy) void run();
            }}
          >
            <input className="input" type="password" autoComplete="off" autoFocus aria-label="An administrator's Waymarks token" placeholder="An administrator's Waymarks token" value={token} onChange={(e) => setToken(e.target.value)} />
            <button type="submit" className="button button-primary" disabled={busy || token.trim() === ""}>
              {busy ? "Setting up" : again ? "Connect again" : jobsWait ? "Set up the jobs" : "Connect"}
            </button>
          </form>
        </>
      )}
      {problem && (
        <p className="form-error" role="alert">
          {problem}
        </p>
      )}
      {done && (
        <ul className="wiki-setup-done" aria-label="What the setup did">
          {[...done.roles, ...done.jobs].map((d) => (
            <li key={d.name} className={d.problem ? "is-bad" : undefined}>
              <strong>{d.title}</strong>: {d.problem ? `it was not set up. ${d.problem}` : d.said}
            </li>
          ))}
          {done.search && (
            <li className={done.search.problem ? "is-bad" : undefined}>
              <strong>Search by meaning</strong>: {done.search.problem || done.search.said}
            </li>
          )}
        </ul>
      )}
    </div>
  );
}

/**
 * The fold. `onChange` is told after a job changed here, so the list of
 * schedules above it, which holds each job's schedule, is read again.
 */
export function WikiJobs({ onChange }: { onChange?: () => void }) {
  const [jobs, setJobs] = useState<WikiJob[] | null>(null);
  const [search, setSearch] = useState<SearchState | undefined>(undefined);
  const [tokens, setTokens] = useState<Tokens | undefined>(undefined);
  const [problem, setProblem] = useState("");
  // The home screen's notice links here with ?wiki=connect: the fold is
  // open and the setup shown. Otherwise it is closed until it is opened.
  const [params] = useSearchParams();
  const asked = params.get("wiki") === "connect";
  const [shown, setShown] = useState(asked);
  const [connecting, setConnecting] = useState(asked); // Connect Waymarks was pressed: the setup is shown
  const body = useId();

  const refresh = useCallback(async () => {
    try {
      // Whether Waymarks knows the tokens is a second look: the fold stands without it.
      const [got, toks] = await Promise.all([listJobs(), readTokens().catch(() => undefined)]);
      setJobs(got.jobs);
      setSearch(got.search);
      setTokens(toks);
      setProblem("");
    } catch (e) {
      setProblem(failure(e, "The wiki upkeep jobs could not be read."));
    }
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  // While a run is under way, or its answer is being written, look again.
  const watching = jobs?.some((j) => (j.last_run && open(j.last_run)) || j.last_written?.state === "applying") ?? false;
  useEffect(() => {
    const timer = window.setInterval(() => void refresh(), watching ? 2000 : 30000);
    return () => window.clearInterval(timer);
  }, [watching, refresh]);

  const waiting = jobs ? jobs.filter(needsSetup) : [];
  const fold = jobs ? foldWords(jobs) : null;
  const searchToConnect = searchWaits(search);
  const searchSays = searchWords(search);
  const refused = refusedTokens(tokens);
  const toConnect = waiting.length > 0 || searchToConnect || refused.length > 0;

  return (
    <section className="wiki-jobs" aria-label="Wiki upkeep">
      {/* The heading is "Wiki upkeep" alone; the counts beside it are not in
          it. The button's hit area is stretched over the whole row
          (wiki-jobs.css), so a press anywhere on the row still folds it. */}
      <div className="wiki-fold">
        <h2 className="wiki-fold-head">
          <button type="button" className="wiki-fold-button" aria-expanded={shown} aria-controls={body} aria-describedby={`${body}-says`} onClick={() => setShown(!shown)}>
            <Icon name={shown ? "chevron" : "caret"} size={18} />
            <span className="wiki-fold-title">Wiki upkeep</span>
          </button>
        </h2>
        <span className="wiki-fold-end" id={`${body}-says`}>
          {fold && <span className="wiki-fold-says">{fold.jobs}</span>}
          {fold && <span className={fold.bad || refused.length > 0 ? "wiki-fold-state is-bad" : "wiki-fold-state"}>{refusedFold(refused) || fold.state}</span>}
          {!fold && problem && <span className="wiki-fold-state is-bad">Could not be read</span>}
        </span>
      </div>
      {/* Kept while closed, so what the setup said and what is open stay. */}
      <div className="wiki-jobs-body" id={body} hidden={!shown}>
        {problem && (
          <p className="form-error wiki-jobs-problem" role="alert">
            {problem}
          </p>
        )}
        {jobs && toConnect && !connecting && (
          <div className="wiki-connect">
            <span className={refused.length > 0 ? "wiki-connect-says is-bad" : "wiki-connect-says"} role={refused.length > 0 ? "alert" : undefined}>
              {refusedWords(refused) || connectWords(waiting.length, jobs.length, searchToConnect)}
            </span>
            <button type="button" className="button" onClick={() => setConnecting(true)}>
              {refused.length > 0 ? "Connect Waymarks again" : "Connect Waymarks"}
            </button>
          </div>
        )}
        {jobs && connecting && (
          <Setup
            waiting={waiting}
            search={searchToConnect}
            refused={refused}
            onDone={() => {
              void refresh();
              onChange?.();
            }}
          />
        )}
        {jobs && (
          <ul className="wiki-jobs-list">
            {jobs.map((j) => (
              <Job
                key={j.name}
                j={j}
                onChanged={() => {
                  void refresh();
                  onChange?.();
                }}
              />
            ))}
          </ul>
        )}
        {searchSays && <p className="quiet wiki-jobs-words wiki-search-says">{searchSays}</p>}
        <Brief
          className="quiet wiki-jobs-words"
          title="Wiki upkeep jobs"
          short="These jobs file what you tell Keystone into pages that cite it. All are off until you switch them on."
          more={[
            "The memory pass first adds what you tell Keystone to your knowledge store, as sources.",
            "Each job runs on a local or trusted model only, with a token of its own, and writes only to your knowledge store.",
            "The daily round (upkeep) does the work of the other three.",
          ]}
        />
      </div>
    </section>
  );
}
