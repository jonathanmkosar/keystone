// The approval card (P7-02): a tool call that waits for the person's answer
// before it runs, drawn under the reply, with what it will do, why it asks,
// what it will be sent, and Approve and Not now. Built from the approved
// card in design/screens/MainDark.html and the design tokens. A card that
// may be answered for good has Always between the two (P10-31).
//
// The approvals a page has seen are kept here, by chat, outside the screens,
// as turns.ts keeps the replies that are arriving. They arrive as approval
// events in a turn's stream (api.ts hands them over), and a chat's are
// forgotten when its turn ends: the step row then says what became of the
// call. docs/architecture/approvals.md has the server's side.
//
// Only the calls that still wait are drawn as cards (interface 036): an
// answered card leaves the stack at once, and its call's step, in the
// reply's work box, wears a tag that says the person approved it.

import { useState, useSyncExternalStore } from "react";
import { useParams } from "react-router";
import { answerApproval, ApiError, onApproval, type Approval } from "./api";
import { alwaysAnswered, answeredTag, answeredWords, thirdAnswer, waitingCards, type ThirdRoute } from "./approvalWords"; // P10-30, P10-31: one answer that is remembered
import { toolTitle } from "./steps";
import { LocationApprovalCard } from "./LocationApproval"; // P10-08: get_location's card has three answers
import { locationTool } from "./locationAsk";
import { onEnd } from "./turns";
import "./approval.css";

const byChat = new Map<string, Map<string, Approval>>();
const shots = new Map<string, Approval[]>();
const listeners = new Set<() => void>();
const none: Approval[] = [];
// The third answer a card was given on this page, by the approval's id, so
// the call's step can say which (interface 036).
const answeredHow = new Map<string, ThirdRoute>();

function put(a: Approval) {
  const kept = byChat.get(a.chat_id) ?? new Map<string, Approval>();
  kept.set(a.id, a);
  byChat.set(a.chat_id, kept);
  shots.set(a.chat_id, [...kept.values()]);
  for (const l of listeners) l();
}

onApproval(put);
onEnd((chatId) => {
  const kept = byChat.get(chatId);
  if (!kept) return;
  for (const id of kept.keys()) answeredHow.delete(id);
  byChat.delete(chatId);
  shots.delete(chatId);
  for (const l of listeners) l();
});

function subscribe(fn: () => void): () => void {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

/** The approvals a chat's turn has asked for, in the order they came. */
export function useApprovals(chatId: string): Approval[] {
  return useSyncExternalStore(subscribe, () => shots.get(chatId) ?? none);
}

/** True while the tool call with this id, in the chat on the screen, waits for the person. */
export function useWaitingFor(callId: string): boolean {
  const { id = "" } = useParams();
  const list = useApprovals(id);
  return list.some((a) => a.call_id === callId && a.status === "pending");
}

/** The tag for the step of a call the person approved on a card, in the chat on the screen, or "". */
export function useAnsweredTag(callId: string): string {
  const { id = "" } = useParams();
  const a = useApprovals(id).find((x) => x.call_id === callId);
  return a ? answeredTag(a, answeredHow.get(a.id)) : "";
}

function pretty(input: unknown): string {
  try {
    return JSON.stringify(input ?? {}, null, 2);
  } catch {
    return String(input);
  }
}

function ApprovalCard({ approval }: { approval: Approval }) {
  const [busy, setBusy] = useState(false);
  const [open, setOpen] = useState(false);
  const [problem, setProblem] = useState("");
  const input = pretty(approval.input);
  const sends = input !== "{}";
  const pending = approval.status === "pending";

  const third = thirdAnswer(approval);
  const [forGood, setForGood] = useState(false);

  async function answer(how: "approve" | "decline" | "approve-task" | "approve-always") {
    setBusy(true);
    setProblem("");
    try {
      const got = await answerApproval(approval, how);
      if (how === "approve-always" || how === "approve-task") answeredHow.set(got.id, how);
      put(got);
      setForGood(how === "approve-always");
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) setProblem("This call was already answered, or its reply has ended.");
      else if (e instanceof ApiError && e.kind === "signed-out") setProblem("You are signed out. Sign in, then answer again.");
      else setProblem("The answer did not reach Keystone. Check that the server is running, then try again.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className={pending ? "approval" : "approval is-answered"} aria-label={pending ? "Approval needed" : "Approval answered"}>
      <div className="approval-head">
        <span className="approval-title">{toolTitle(approval.tool, JSON.stringify(approval.input ?? {}))}</span>
        <span className="approval-why">{approval.why}</span>
      </div>
      <p className="approval-summary">{approval.summary}</p>
      {sends && (
        <>
          <button type="button" className="approval-toggle" aria-expanded={open} onClick={() => setOpen((o) => !o)}>
            {open ? "Hide what it will be sent" : "Show what it will be sent"}
          </button>
          {open && <pre className="approval-input">{input}</pre>}
        </>
      )}
      {pending ? (
        <>
          <div className="approval-actions">
            <button type="button" className="button button-primary approval-button" disabled={busy} onClick={() => void answer("approve")}>
              Approve
            </button>
            {third && (
              <button type="button" className="button approval-button" disabled={busy} onClick={() => void answer(third.how)}>
                {third.label}
              </button>
            )}
            <button type="button" className="approval-later" disabled={busy} onClick={() => void answer("decline")}>
              Not now
            </button>
          </div>
          {third && <p className="approval-hint">{third.hint}</p>}
        </>
      ) : (
        <p className="approval-state" role="status">
          {forGood && approval.status === "approved" ? alwaysAnswered : answeredWords(approval)}
        </p>
      )}
      {problem && (
        <p className="approval-problem" role="alert">
          {problem}
        </p>
      )}
    </section>
  );
}

/**
 * The approval cards of the chat's turn that still wait, under its reply.
 * Nothing when none waits: an answered card is not kept in a stack, its
 * call's step in the work box says it was approved (interface 036).
 */
export function Approvals({ chatId }: { chatId: string }) {
  const list = waitingCards(useApprovals(chatId));
  if (list.length === 0) return null;
  return (
    <div className="approvals">
      {list.map((a) => (
        a.tool === locationTool ? <LocationApprovalCard key={a.id} approval={a} onAnswered={put} /> : <ApprovalCard key={a.id} approval={a} />
      ))}
    </div>
  );
}
