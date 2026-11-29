// Location when the agent needs it (P10-08): get_location's approval card,
// with three answers where every other tool's card has two. "Allow for my
// account" stores the policy always for get_location and approves this
// call; "Allow this time" approves this call; "Don't allow" declines it.
// It is the approval card of Approval.tsx in its look (approval.css), and
// Approval.tsx draws it for a get_location call. There is no mockup of the
// third answer: it is built from the tokens and is provisional.

import { useState } from "react";
import { answerApproval, ApiError, setToolPolicy, type Approval } from "./api";
import { cardAnswers, cardEffect, cardWords, type CardAnswer } from "./locationAsk";
import "./approval.css";

const answered: Record<string, string> = {
  declined: cardWords.declined,
  expired: cardWords.expired,
  stopped: cardWords.stopped,
};

/** get_location's card: why it asks, and the three answers. onAnswered is given the approval as the server answered it. */
export function LocationApprovalCard({ approval, onAnswered }: { approval: Approval; onAnswered: (a: Approval) => void }) {
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const [forAccount, setForAccount] = useState(false);
  const pending = approval.status === "pending";

  async function answer(how: CardAnswer) {
    setBusy(true);
    setProblem("");
    const effect = cardEffect(how);
    try {
      if (effect.policy) {
        await setToolPolicy(approval.tool, effect.policy);
        setForAccount(true);
      }
      onAnswered(await answerApproval(approval, effect.answer));
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) setProblem("This call was already answered, or its reply has ended.");
      else if (e instanceof ApiError && e.kind === "signed-out") setProblem("You are signed out. Sign in, then answer again.");
      else setProblem("The answer did not reach Keystone. Check that the server is running, then try again.");
    } finally {
      setBusy(false);
    }
  }

  const done = approval.status === "approved" ? (forAccount ? cardWords.account : cardWords.once) : (answered[approval.status] ?? approval.status);
  return (
    <section className={pending ? "approval" : "approval is-answered"} aria-label={pending ? "Approval needed" : "Approval answered"}>
      <div className="approval-head">
        <span className="approval-title">{cardWords.title}</span>
        <span className="approval-why">{approval.why}</span>
      </div>
      <p className="approval-summary">{cardWords.summary}</p>
      {pending ? (
        <div className="approval-actions">
          {cardAnswers.map((a, i) => (
            <button key={a.key} type="button" className={i === 0 ? "button button-primary approval-button" : "approval-later"} disabled={busy} onClick={() => void answer(a.key)}>
              {a.label}
            </button>
          ))}
        </div>
      ) : (
        <p className="approval-state" role="status">
          {done}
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
