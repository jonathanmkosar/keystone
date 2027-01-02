// Waymarks on the Memory screen (P12-01). A person whose memory is not in
// Waymarks is offered one that Keystone runs for them, when the admin turned
// that on (decision 1131), or gives the address of theirs and an administrator's token, once,
// and Keystone does the rest (decision 1071). One whose memory is there is
// offered what Keystone's built-in memory still holds, to be sent across
// (decision 1072). The token typed here goes with that one call and is
// cleared from the page whatever the answer.

import { useCallback, useEffect, useId, useState } from "react";
import { ApiError, call } from "./api";
import { Icon } from "./Icon";
import { Brief } from "./Info"; // a short line, the rest behind an i (decision 1089)
import { connectedWords, sentWords, waitingWords, type Connected, type MoveReport, type MoveState } from "./waymarksMove";
import { ownRoute, ownState } from "./waymarksOwn";
import "./memory-waymarks.css";

const base = "/api/v1/knowledge/waymarks";

function failure(e: unknown, fallback: string): string {
  if (e instanceof ApiError && e.said) {
    const s = e.said.charAt(0).toUpperCase() + e.said.slice(1);
    return /[.!?]$/.test(s) ? s : `${s}.`;
  }
  if (e instanceof ApiError && e.kind === "not-ready") return "The server did not answer. Check that it is running.";
  return fallback;
}

/** `onChanged` is told when the person's knowledge store may have changed. */
export function MemoryWaymarks({ adapter, onChanged, onSignedOut }: { adapter: string; onChanged: () => void; onSignedOut: () => void }) {
  const [move, setMove] = useState<MoveState | undefined>(undefined);
  const [offered, setOffered] = useState(false);
  const [given, setGiven] = useState(false);
  const [open, setOpen] = useState(false);
  const [address, setAddress] = useState("");
  const [token, setToken] = useState("");
  const [jobs, setJobs] = useState(false);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const [connected, setConnected] = useState<Connected | undefined>(undefined);
  const [sent, setSent] = useState<MoveReport | undefined>(undefined);
  const id = useId();

  const look = useCallback(async () => {
    try {
      const got = (await call("GET", `${base}/move`)) as MoveState | undefined;
      if (!got?.counts) return;
      setMove(got);
      setAddress((had) => had || got.address || "");
    } catch (e) {
      // The screen stands without it.
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
    }
  }, [onSignedOut]);

  useEffect(() => {
    void look();
  }, [look, adapter]);

  useEffect(() => {
    let live = true;
    call("GET", ownRoute).then(
      (got) => live && setOffered(ownState(got).offered),
      () => {}, // not offered, then
    );
    return () => {
      live = false;
    };
  }, []);

  // The one Keystone runs for them: nothing to type.
  async function use() {
    setBusy(true);
    setProblem("");
    setConnected(undefined);
    try {
      await call("POST", ownRoute);
      setGiven(true);
      setOpen(false);
      onChanged();
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setProblem(failure(e, "Waymarks could not be started. Your memory is as it was."));
    }
    setBusy(false);
  }

  async function connect() {
    setBusy(true);
    setProblem("");
    setConnected(undefined);
    const pasted = token.trim();
    setToken("");
    try {
      const got = (await call("POST", `${base}/connect`, { address: address.trim(), admin_token: pasted, jobs })) as Connected;
      setConnected(got);
      if (got.store.answers) setOpen(false);
      onChanged();
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setProblem(failure(e, "Waymarks was not connected. Check the address and that Waymarks is running, then try again."));
    }
    setBusy(false);
  }

  async function send() {
    setBusy(true);
    setProblem("");
    setSent(undefined);
    try {
      setSent((await call("POST", `${base}/move`)) as MoveReport);
      onChanged();
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else setProblem(failure(e, "The sending stopped. What went is remembered, so sending again goes on from there."));
    }
    await look();
    setBusy(false);
  }

  const inWaymarks = adapter === "waymarks";
  const waiting = inWaymarks ? waitingWords(move) : "";
  const did = connected && connectedWords(connected);
  const went = sent && sentWords(sent);
  if (inWaymarks && !waiting && !did && !went && !problem && !given) return null;
  const parts = connected ? [...connected.roles, ...connected.jobs, ...(connected.search ? [{ name: "search", title: "Search by meaning", ...connected.search }] : [])] : [];

  return (
    <section className="mem-group" aria-labelledby={`${id}-head`}>
      <header className="mem-group-head">
        <h2 id={`${id}-head`} className="mem-group-name">
          Waymarks
        </h2>
      </header>
      <div className="mem-way">
        {!inWaymarks && (
          <div className="mem-way-row">
            <p>
              {offered
                ? "Keep your memory in a wiki of your own, run here by Keystone. What it holds now stays, and can be sent across after."
                : "If you have a Waymarks wiki of your own, Keystone can keep your memory there. What it holds now stays here, and can be sent across after."}
            </p>
            {offered && (
              <button type="button" className="button button-primary" disabled={busy} onClick={() => void use()}>
                <Icon name="plug" size={16} />
                {busy && !open ? "Starting yours" : "Use Waymarks"}
              </button>
            )}
            {!open && (
              <button type="button" className="button" disabled={busy} onClick={() => setOpen(true)}>
                <Icon name="plus" size={16} />
                {offered ? "I have one elsewhere" : "Connect Waymarks"}
              </button>
            )}
          </div>
        )}
        {!inWaymarks && open && (
          <form
            className="mem-form"
            onSubmit={(e) => {
              e.preventDefault();
              if (!busy && address.trim() && token.trim()) void connect();
            }}
          >
            <label className="mem-field">
              <span className="mem-field-name">The address of your Waymarks</span>
              <input className="mem-input" type="url" inputMode="url" autoComplete="off" spellCheck={false} placeholder="http://127.0.0.1:7878" value={address} onChange={(e) => setAddress(e.target.value)} />
            </label>
            <label className="mem-field">
              <span className="mem-field-name">An administrator's Waymarks token</span>
              <input className="mem-input" type="password" autoComplete="off" value={token} onChange={(e) => setToken(e.target.value)} />
            </label>
            <Brief
              className="quiet mem-small"
              title="An administrator's token"
              short="Used once to connect, and not kept."
              more={[
                "To get one: in Waymarks, open Admin, People and agents, then your own name, and issue a token.",
                "With it Keystone makes two agents of its own there: one that reads, and one that adds what it learns.",
                "Their tokens are kept in your vault.",
              ]}
            />
            <label className="mem-way-check">
              <input type="checkbox" checked={jobs} onChange={(e) => setJobs(e.target.checked)} />
              <span>Set up the wiki upkeep jobs too. They stay off until you switch them on, under Scheduled.</span>
            </label>
            <div className="mem-edit-actions">
              <button type="submit" className="button button-primary" disabled={busy || !address.trim() || !token.trim()}>
                {busy ? "Connecting" : "Connect"}
              </button>
              <button
                type="button"
                className="button"
                disabled={busy}
                onClick={() => {
                  setOpen(false);
                  setToken("");
                  setProblem("");
                }}
              >
                Cancel
              </button>
            </div>
          </form>
        )}
        {inWaymarks && given && (
          <p className="mem-said" role="status">
            Your memory is kept in your Waymarks now.
          </p>
        )}
        {problem && (
          <p className="mem-problem" role="alert">
            {problem}
          </p>
        )}
        {did && (
          <div className={did.problem ? "mem-problem" : "mem-said"} role={did.problem ? "alert" : "status"}>
            <p>{did.text}</p>
            <ul className="mem-skipped" aria-label="What connecting did">
              {parts.map((p) => (
                <li key={p.name}>
                  <strong>{p.title}</strong>: {p.problem || p.said}
                </li>
              ))}
            </ul>
          </div>
        )}
        {went && (
          <div className={went.problem ? "mem-problem" : "mem-said"} role={went.problem ? "alert" : "status"}>
            <p>{went.text}</p>
            {sent.items.length > 0 && (
              <ul className="mem-skipped" aria-label="What did not simply go">
                {sent.items.map((it) => (
                  <li key={`${it.kind} ${it.space} ${it.title} ${it.outcome}`}>
                    <strong>{it.title}</strong>, in {it.space}: {it.why}
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
        {waiting && (
          <div className="mem-way-row">
            <p>{waiting}</p>
            <button type="button" className="button button-primary" disabled={busy} onClick={() => void send()}>
              {busy ? "Sending" : "Send them to Waymarks"}
            </button>
          </div>
        )}
      </div>
    </section>
  );
}
