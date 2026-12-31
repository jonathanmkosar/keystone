// The Agents page (P8-13): what works for the person by itself, in every
// chat. What waits for them is first, then what is at work, each with
// Stop, then what has ended, a page at a time. The iPhone app's Tasks tab
// is the same list. docs/architecture/jobs.md.

import { useCallback, useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import { AgentsSwitch } from "./AgentsSwitch";
import { isOpen, kindName, readAgainIn, rowsOf, type AgentRow } from "./agentsRules";
import { ApiError, stopTask } from "./api";
import { StatusPill } from "./Operations";
import { readTasksPage, withEarlier, type OpsTask } from "./operationsCalls";
import { sentence, Waiting } from "./SettingsParts";
import { ago } from "./sideMenuRules";
import { stopSubagent, workingSubagents, type Subagent } from "./subagentCalls";
import "./skills.css";
import "./agents.css";

type Read = { tasks: OpsTask[]; subs: Subagent[] };

export function Agents({ onSignedOut }: { onSignedOut: () => void }) {
  const [read, setRead] = useState<Read | null>(null);
  const [failed, setFailed] = useState(false);
  const [earlier, setEarlier] = useState<OpsTask[]>([]);
  // The page after the last one read: null until one was, "" when there is none.
  const [next, setNext] = useState<string | null>(null);
  const first = useRef("");
  const [reading, setReading] = useState(false);
  const [turn, setTurn] = useState(0);
  const again = useCallback(() => setTurn((n) => n + 1), []);

  useEffect(() => {
    let live = true;
    let timer = 0;
    Promise.all([readTasksPage(), workingSubagents()]).then(
      ([page, subs]) => {
        if (!live) return;
        first.current = page.next ?? "";
        setRead({ tasks: page.tasks, subs });
        setFailed(false);
        timer = window.setTimeout(again, readAgainIn(subs.length > 0 || page.tasks.some(isOpen)));
      },
      (e: unknown) => {
        if (!live) return;
        if (e instanceof ApiError && e.kind === "signed-out") {
          onSignedOut();
          return;
        }
        setFailed(true);
        timer = window.setTimeout(again, readAgainIn(false));
      },
    );
    return () => {
      live = false;
      window.clearTimeout(timer);
    };
    // onSignedOut is the same function for the life of the page.
  }, [turn, again]);

  async function more() {
    setReading(true);
    try {
      const page = await readTasksPage(next ?? first.current);
      setEarlier((had) => withEarlier(had, page.tasks));
      setNext(page.next ?? "");
    } catch {
      // The button stays, to try again.
    } finally {
      setReading(false);
    }
  }

  const rows = read ? rowsOf(withEarlier(read.tasks, earlier), read.subs) : null;
  const hasMore = (next ?? first.current) !== "";
  const nothing = rows !== null && rows.waiting.length + rows.working.length + rows.ended.length === 0;

  return (
    <div className="skills-page agents-page">
      <div className="skills-head">
        <h1 className="page-title">Agents</h1>
      </div>
      <AgentsSwitch onChange={again} />
      {!rows && <Waiting state={failed ? "failed" : "loading"} what="Your agents" onRetry={again} />}
      {nothing && <p className="quiet">Nothing has run yet. Ask in a chat for something to be done in the background.</p>}
      {rows && <Group name="Waiting for you" rows={rows.waiting} onChanged={again} />}
      {rows && <Group name="Working" rows={rows.working} onChanged={again} />}
      {rows && <Group name="Ended" rows={rows.ended} onChanged={again} />}
      {rows && hasMore && (
        <div>
          <button type="button" className="button" disabled={reading} onClick={() => void more()}>
            {reading ? "Reading" : "Show earlier"}
          </button>
        </div>
      )}
    </div>
  );
}

function Group({ name, rows, onChanged }: { name: string; rows: AgentRow[]; onChanged: () => void }) {
  if (rows.length === 0) return null;
  return (
    <section className="skills-found" aria-label={name}>
      <h2 className="ops-over">{name}</h2>
      <div className="set-card">
        {rows.map((r) => (
          <Row key={r.id} row={r} onChanged={onChanged} />
        ))}
      </div>
    </section>
  );
}

function Row({ row, onChanged }: { row: AgentRow; onChanged: () => void }) {
  const [stopping, setStopping] = useState(false);
  const [problem, setProblem] = useState("");
  async function stop() {
    setStopping(true);
    setProblem("");
    try {
      if (row.kind === "subagent") await stopSubagent(row.chat, row.id);
      else await stopTask(row.chat, row.id);
      onChanged();
    } catch {
      setProblem("The stop did not reach Keystone. Try again.");
    } finally {
      setStopping(false);
    }
  }
  return (
    <div className="set-item agents-row" data-agent={row.kind}>
      <Link to={`/chats/${row.opens}`} className="set-item-main agents-row-open">
        <span className="set-item-title">{row.title}</span>
        {row.line && <span className="set-hint agents-row-line">{sentence(row.line)}</span>}
        <span className="set-hint">
          {kindName[row.kind]} · {ago(row.created)}
        </span>
      </Link>
      <div className="agents-row-end">
        <StatusPill status={row.status} waiting={row.waiting && isOpen(row)} />
        {isOpen(row) && (
          <button type="button" className="button set-small" disabled={stopping} aria-label={`Stop ${row.title}`} onClick={() => void stop()}>
            {stopping ? "Stopping" : "Stop"}
          </button>
        )}
      </div>
      {problem && (
        <p className="form-error" role="alert">
          {problem}
        </p>
      )}
    </div>
  );
}
