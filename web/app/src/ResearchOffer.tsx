// The research card in the chat (P8-07): drawn in place of a reply when
// Auto read the message as one for research, or below a reply that carries
// "Research this instead". It shows the question, the plan once it is made
// (a line while it is made), the budget, about how long, and why, and asks:
// Start research, Just answer, or Edit plan, which lets the person change,
// add or remove parts and then start. Nothing beyond the plan starts until
// it is answered. Once started, the card is the task's own card, under way.
//
// Provisional: there is no mockup of the card (the agent mockups, P1-05,
// are not approved). It is built from the tokens in design/README.md and
// the approval card, and says so in research-offer.css. The words are in
// researchOfferWords.ts. docs/architecture/research-mode.md has the server.

import { useEffect, useState } from "react";
import { ApiError } from "./api";
import { Icon } from "./Icon";
import { ResearchCard } from "./Research";
import {
  answerCard,
  openCard,
  researchTerms,
  startCard,
  useResearch,
  type Research,
  type ResearchOffered,
} from "./researchCalls";
import { budgetWords, cardAfter, cardHead, cardProblem, minutesWords, planProblem, tidyPlan } from "./researchOfferWords";
import { extendsWords, insteadWords } from "./researchOfferWords"; // P8-09: a card that extends the chat's report
import { SpinMark } from "./Spinner";
import { isActive, join, useLive } from "./turns";
import "./research-offer.css";

type Part = { title: string; task: string };

function problemOf(e: unknown): string {
  if (e instanceof ApiError) return cardProblem(e.code, e.said, e.kind === "signed-out");
  return cardProblem(undefined, undefined, false);
}

/** The parts while the person edits them: each a title and what to find out, removable, and one more to add. */
function EditPlan({ plan, most, busy, onStart, onCancel }: { plan: Part[]; most: number; busy: boolean; onStart: (p: Part[]) => void; onCancel: () => void }) {
  const [parts, setParts] = useState<Part[]>(plan);
  const problem = planProblem(parts, most);
  const set = (i: number, p: Partial<Part>) => setParts((ps) => ps.map((x, j) => (j === i ? { ...x, ...p } : x)));
  return (
    <div className="offer-edit">
      <ol className="offer-edit-parts" aria-label="The parts of the plan">
        {parts.map((p, i) => (
          <li key={i} className="offer-edit-part">
            <div className="offer-edit-row">
              <input className="input offer-edit-title" aria-label={`Part ${i + 1}: title`} placeholder="Title" value={p.title} onChange={(e) => set(i, { title: e.target.value })} />
              <button type="button" className="offer-edit-remove" aria-label={`Remove part ${i + 1}`} title="Remove this part" disabled={busy} onClick={() => setParts((ps) => ps.filter((_, j) => j !== i))}>
                <Icon name="close" size={14} />
              </button>
            </div>
            <textarea className="input offer-edit-task" aria-label={`Part ${i + 1}: what to find out`} placeholder="What to find out" rows={2} value={p.task} onChange={(e) => set(i, { task: e.target.value })} />
          </li>
        ))}
      </ol>
      <button type="button" className="offer-add" disabled={busy || (most > 0 && parts.length >= most)} onClick={() => setParts((ps) => [...ps, { title: "", task: "" }])}>
        <Icon name="plus" size={14} />
        Add a part
      </button>
      {problem && <p className="offer-note">{problem}</p>}
      <div className="offer-actions">
        <button type="button" className="button button-primary offer-button" disabled={busy || problem !== ""} onClick={() => onStart(tidyPlan(parts))}>
          Start with these parts
        </button>
        <button type="button" className="offer-quiet" disabled={busy} onClick={onCancel}>
          Cancel
        </button>
      </div>
    </div>
  );
}

/** The card of one task made for it. */
function OfferCard({ chatId, task }: { chatId: string; task: Research }) {
  const card = task.card!;
  const [editing, setEditing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const [most, setMost] = useState(0);
  const turnBusy = isActive(useLive(chatId));

  useEffect(() => {
    if (!editing || most > 0) return;
    if (card.extends) return setMost(card.extends.parts); // P8-09: an extension's own most parts
    researchTerms().then(
      (t) => setMost(t.parts),
      () => {}, // the server checks it either way
    );
  }, [editing, most, card.extends]);

  // Started: the task's own card, under way, then its note below.
  if (card.state === "started" || card.state === "edited") {
    const open = task.status === "queued" || task.status === "running" || task.status === "paused";
    if (open) return <ResearchCard chatId={chatId} task={task} onChange={() => {}} />;
    return (
      <p className="offer-done">
        <Icon name="search" size={16} />
        <span>
          {cardHead(card, task)}: “{task.title}”. {task.status === "done" ? (card.extends ? "The report's new version is further down this chat." : "Its report is further down this chat.") : "It ended; its note is further down this chat."}
        </span>
      </p>
    );
  }

  async function run(what: () => Promise<void>) {
    setBusy(true);
    setProblem("");
    try {
      await what();
    } catch (e) {
      setProblem(problemOf(e));
    } finally {
      setBusy(false);
    }
  }
  const start = (plan?: Part[]) => run(async () => void (await startCard(chatId, task.id, plan)));
  const answer = () =>
    run(async () => {
      const got = await answerCard(chatId, task.id);
      if (got.turnId) join(chatId, got.turnId);
    });

  const after = cardAfter(card, task);
  const asking = card.state === "waiting" && task.status !== "failed";
  return (
    <section className={asking ? "offer is-asking" : "offer"} aria-label="Research card">
      <div className="offer-head">
        <Icon name="search" size={16} />
        <span className="offer-kind">Research</span>
        <span className="offer-title">{cardHead(card, task)}</span>
      </div>
      <p className="offer-question">{task.question}</p>
      {asking && card.extends && <p className="offer-why">{extendsWords(card)}</p>}
      {asking && !card.ready && (
        <p className="offer-planning" role="status">
          <SpinMark size={18} />
          <span>Keystone is splitting the question into parts. It asks before anything more starts.</span>
        </p>
      )}
      {asking && card.ready && !editing && (
        <>
          <div className="offer-heading">The plan</div>
          <ol className="research-plan" aria-label="The plan">
            {task.plan.map((p, i) => (
              <li key={i}>
                <strong>{p.title}</strong>: {p.task}
              </li>
            ))}
          </ol>
        </>
      )}
      {asking && card.ready && editing && <EditPlan plan={task.plan} most={most} busy={busy} onStart={(p) => void start(p)} onCancel={() => setEditing(false)} />}
      {asking && (
        <dl className="offer-facts">
          <div>
            <dt>Budget</dt>
            <dd>{budgetWords(task.budget_micros)}</dd>
          </div>
          {card.minutes > 0 && (
            <div>
              <dt>Time</dt>
              <dd>{minutesWords(card.minutes)}, in the background</dd>
            </div>
          )}
        </dl>
      )}
      {asking && <p className="offer-why">{card.why}</p>}
      {after && <p className="offer-note">{after}</p>}
      {card.state === "waiting" && !editing && (
        <div className="offer-actions">
          {asking && (
            <button type="button" className="button button-primary offer-button" disabled={busy || !card.ready} onClick={() => void start()}>
              Start research
            </button>
          )}
          <button type="button" className="button offer-button" disabled={busy || (card.offer === "card" && turnBusy)} onClick={() => void answer()}>
            Just answer
          </button>
          {asking && (
            <button type="button" className="offer-quiet" disabled={busy || !card.ready} onClick={() => setEditing(true)}>
              <Icon name="pencil" size={14} />
              Edit plan
            </button>
          )}
        </div>
      )}
      {problem && (
        <p className="offer-problem" role="alert">
          {problem}
        </p>
      )}
    </section>
  );
}

/**
 * The card of research offered in place of a turn's reply. Nothing until the
 * page has the task; the reply's own words stand in until then.
 */
export function ResearchOfferReply({ chatId, offer }: { chatId: string; offer: ResearchOffered }) {
  const task = useResearch(chatId).find((t) => t.id === offer.research_id);
  if (!task?.card) return null;
  return <OfferCard chatId={chatId} task={task} />;
}

/** Below a reply research was offered on: "Research this instead", then its card. */
export function ResearchOfferBelow({ chatId, offer }: { chatId: string; offer: ResearchOffered }) {
  const task = useResearch(chatId).find((t) => t.id === offer.research_id);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  if (task?.card) return <OfferCard chatId={chatId} task={task} />;
  const instead = insteadWords(offer.kind); // P8-09: "Extend the report instead" for a follow-up on the chat's report
  async function open() {
    setBusy(true);
    setProblem("");
    try {
      await openCard(chatId, offer.turn_id);
    } catch (e) {
      setProblem(problemOf(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="offer-instead">
      <button type="button" className="copy-button" title={instead.title} disabled={busy} onClick={() => void open()}>
        <Icon name="search" size={14} />
        <span className="action-label">{instead.label}</span>
      </button>
      {problem && (
        <p className="offer-problem" role="alert">
          {problem}
        </p>
      )}
    </div>
  );
}

/** Whether a reply is drawn as the card: research was offered in its place and the page has the task. */
export function useOfferedInPlace(chatId: string, offer: ResearchOffered | undefined): boolean {
  const tasks = useResearch(chatId);
  return offer?.offer === "card" && tasks.some((t) => t.id === offer.research_id && t.card !== undefined);
}
