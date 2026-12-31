// The conversation as it is drawn: the person's messages as bubbles, and each
// reply as its steps (thinking and tool calls), its text, and any error.
// This file only draws. layout.ts turns the record and a reply still
// arriving into the items drawn here.

import { Fragment, useEffect, useRef, useState, type KeyboardEvent, type MouseEvent } from "react";
import { announce } from "./announce";
import { useNarrow } from "./PhoneSheet";
import { useParams } from "react-router";
import { listSettings, type Block, type TurnRoute } from "./api";
import { RouteLine, RouteNotice, StrongerButton } from "./AutoParts";
import { useAnsweredTag, useWaitingFor } from "./Approval";
import { ArtifactCard, isArtifactCard } from "./ArtifactCard";
import { ReplyNotices, SaidMedia } from "./Attachments";
import { useChatUploads } from "./uploads";
import { Icon } from "./Icon";
import { CopyButton, Markdown } from "./Markdown";
import { InlineVisuals } from "./InlineVisuals";
import { LocationMark } from "./LocationControl";
import { InspectButton, PinButton, SaidActions } from "./MessageActions";
import { openInspector } from "./Inspector";
import { codeOf } from "./codeWords";
import { errorLabel, toolLine } from "./steps";
import { couldNot, type AskedMessage, type FailedStep, type StepProblem } from "./stepProblems";
import { ReplyRecovery, RunAgain } from "./ReplyRecovery";
import { gatherWork, workLabel, type WorkEntry, type WorkRow } from "./workBox";
import { CitationSources, sourcesOf } from "./citations";
import { DoneUnder } from "./Done";
import { useNotRight } from "./Fixes";
import { useDoneIn } from "./doneCalls";
import { TaskNote } from "./Tasks";
import { isSubagentsStep, SubagentLanes } from "./Subagents";
import { ReplySpinner, SpinMark } from "./Spinner";
import { WaitSpinner } from "./WaitLine"; // P10-12: waiting words and songs
import { waitsAtFoot } from "./waiting";
import { ResearchOfferBelow, ResearchOfferReply, useOfferedInPlace } from "./ResearchOffer";
import { useResearchOffer } from "./researchCalls";
import { withoutCardMessage } from "./proposedWords";
import type { Thing } from "./doneWords";
import { canChange, waitWords, type Waiting } from "./steering";
import { dropWaiting, sendNow } from "./turns";

export type Step =
  | { kind: "thinking"; text: string; running: boolean; seconds?: number }
  // problem is why it failed, where the server could say (decision 1014, stepProblems.ts).
  | { kind: "tool"; id: string; name: string; input: string; running: boolean; result?: string; failed?: boolean; problem?: StepProblem };

export type Part =
  | { kind: "steps"; steps: Step[] }
  | { kind: "text"; text: string }
  | { kind: "error"; text: string }
  | { kind: "note"; text: string }
  // Keystone's own note at the end of a reply that reached the turn's step limit.
  | { kind: "limit"; text: string }
  // A background task's note, with its result (P8-01, Tasks.tsx).
  | { kind: "task"; text: string; messageId: number; chatId: string };

export type Item =
  // id is the message's, for its Pin action (P5-04). blocks are its content,
  // for its images and files (P9-02). located says it went with the person's
  // location, and place is the line the model was given (P10-06).
  // at is when it was written, for the outline (P10-15); absent until kept.
  | { kind: "user"; key: string; text: string; files: string[]; id?: number; blocks?: Block[]; located?: boolean; place?: string; at?: string; waiting?: Waiting }
  // turnId is the turn that wrote the reply, for Inspect, and pinId the
  // message of it a pin goes on: its last with text (P5-04).
  | { kind: "reply"; key: string; parts: Part[]; streaming: boolean; turnId?: string; pinId?: number; route?: TurnRoute; at?: string };

function seconds(n: number): string {
  const whole = Math.max(1, Math.round(n));
  return whole === 1 ? "1 second" : `${whole} seconds`;
}

// spin: the step is the last thing in a reply still being written, so the
// turning mark starts its line and the caret moves to the end.
function ThinkingStep({ step, spin = false, defaultOpen = false }: { step: Extract<Step, { kind: "thinking" }>; spin?: boolean; defaultOpen?: boolean }) {
  const [open, setOpen] = useState(defaultOpen);
  const label = step.running ? "Thinking" : step.seconds !== undefined ? `Thought for ${seconds(step.seconds)}` : "Thought";
  const caret = (
    <span className={[open ? "step-caret is-open" : "step-caret", spin ? "step-caret-end" : ""].filter(Boolean).join(" ")}>
      <Icon name="caret" size={16} />
    </span>
  );
  // A model may keep its thinking to itself. Then there is nothing to open.
  if (step.text === "") {
    return (
      <div className={step.running ? "step is-running" : "step"} role={spin ? "status" : undefined}>
        {spin ? <SpinMark size={20} /> : <Icon name="caret" size={16} />}
        {step.running ? label : `${label}. The model kept it to itself.`}
      </div>
    );
  }
  return (
    <>
      <button type="button" className={step.running ? "step step-button is-running" : "step step-button"} aria-expanded={open} onClick={() => setOpen((o) => !o)}>
        {spin ? <SpinMark size={20} /> : caret}
        {label}
        {spin && caret}
      </button>
      {open && <div className="step-body step-thinking">{step.text}</div>}
    </>
  );
}

function pretty(json: string, tool = ""): string {
  const code = codeOf(tool, json);
  if (code) return code;
  try {
    return JSON.stringify(JSON.parse(json), null, 2);
  } catch {
    return json;
  }
}

// One tool call: a readable line of what it is doing or did, a few words on
// the right about what came back, and, opened, what it was sent and what it
// gave back. It is closed until the person opens it. steps.ts writes the line.
function ToolStep({ step, spin = false }: { step: Extract<Step, { kind: "tool" }>; spin?: boolean }) {
  const [open, setOpen] = useState(false);
  const input = step.input.trim();
  const sent = input !== "" && input !== "{}";
  const line = toolLine(step.name, input, step.result);
  const error = step.failed ? errorLabel(step.result, step.problem) : undefined;
  // A call that waits for the person's approval has not started (P7-02).
  const waiting = useWaitingFor(step.id) && step.running;
  // A call the person approved on a card says so here: its card is gone (interface 036).
  const approved = useAnsweredTag(step.id);
  const tagged = (meta: string) => [approved, meta].filter((w) => w !== "").join(" · ");
  // A tool that failed outright: a cross, what could not be done, and why
  // on the right (decision 1014). One that was not run, was declined or was
  // stopped keeps what the model asked for and its plain tag.
  const broke = !waiting && !step.running && error?.broke === true;
  // A step that gave no result says what the model asked for, not what was done.
  const label = waiting ? line.asked : step.running ? line.running : broke ? couldNot(line.asked) : error ? line.asked : line.done;
  const className = ["step", "step-tool", step.running && !waiting ? "is-running" : "", broke ? "is-failed" : ""].filter(Boolean).join(" ");
  const end = waiting ? (
    <span className="step-meta">waiting for you</span>
  ) : step.running ? (
    <span className="step-meta">{tagged("running")}</span>
  ) : error ? (
    <span className={error.broke ? "step-why" : "step-tag"}>{error.text}</span>
  ) : tagged(line.meta) !== "" ? (
    <span className="step-meta">{tagged(line.meta)}</span>
  ) : null;
  const body = (
    <>
      {spin && step.running && !waiting ? <SpinMark size={20} /> : <Icon name={broke ? "close" : line.icon} size={16} />}
      <span className="step-label" title={step.name}>
        {label}
      </span>
      {end}
    </>
  );
  if (!sent && step.result === undefined) {
    return (
      <div className={className} role={step.running ? "status" : undefined}>
        {body}
      </div>
    );
  }
  return (
    <>
      <button type="button" className={className + " step-button"} aria-expanded={open} onClick={() => setOpen((o) => !o)}>
        {body}
        <span className={open ? "step-caret is-open" : "step-caret"}>
          <Icon name="caret" size={16} />
        </span>
      </button>
      {open && (
        <div className="step-body">
          <div className="step-heading">Tool</div>
          <div className="step-name">{step.name}</div>
          {sent && (
            <>
              <div className="step-heading">Sent</div>
              <pre className="step-pre">{pretty(input, step.name)}</pre>
            </>
          )}
          {step.result !== undefined && (
            <>
              <div className="step-heading">{step.failed ? "Came back with an error" : "Came back"}</div>
              <pre className="step-pre">{step.result}</pre>
            </>
          )}
        </div>
      )}
    </>
  );
}

/** A card of its own in the steps: an artifact or the sub-agents' lanes, which stay in sight. */
function isCard(s: Step): boolean {
  return s.kind === "tool" && (isArtifactCard(s) || isSubagentsStep(s));
}

// interface.work_box_said_chars, read once a page: how long a line said
// between steps may be and still be drawn inside the work box.
let saidChars = 280;
let saidAsked = false;

function readSaidChars() {
  if (saidAsked) return;
  saidAsked = true;
  listSettings().then(
    ({ settings }) => {
      const n = Number(settings.find((s) => s.key === "interface.work_box_said_chars")?.value);
      if (Number.isFinite(n) && n >= 0) saidChars = n;
    },
    () => {
      // The default stands.
    },
  );
}

/** The artifact cards and sub-agents' lanes of some steps, which stay in sight. */
function StepCards({ steps }: { steps: Step[] }) {
  return <>{steps.filter(isCard).map((s, i) => (s.kind !== "tool" ? null : isArtifactCard(s) ? <ArtifactCard key={s.id || i} step={s} /> : <SubagentLanes key={s.id || i} step={s} />))}</>;
}

// All of a reply's thinking and tool calls are one box (workBox.ts,
// gatherWork), closed until the person opens it. Its line says what is
// happening while the reply runs, with the turning mark when the work is
// the last thing, and a summary once it is done. Opened, the steps are
// listed in order with the short lines the model said between them, the
// thinking is shown open, and on Auto the last line says which model wrote
// the reply and why. Artifact cards and sub-agents' lanes are drawn under
// the box, never inside it.
function Steps({
  rows,
  cards,
  route,
  chatId,
  turnId,
  spinLast = false,
  live = false,
}: {
  rows: WorkRow<Step>[];
  cards: Step[];
  route?: TurnRoute;
  chatId: string;
  turnId?: string;
  spinLast?: boolean;
  live?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const shown = rows.filter((r) => r.kind === "said" || !isCard(r.step));
  const work = shown.flatMap((r) => (r.kind === "step" ? [r.step] : []));
  const lastTool = [...work].reverse().find((s): s is Extract<Step, { kind: "tool" }> => s.kind === "tool");
  const waiting = useWaitingFor(lastTool?.id ?? "") && lastTool?.running === true;
  const entries: WorkEntry[] = work.map((s) => {
    if (s.kind === "thinking") return { kind: "thinking", running: s.running, seconds: s.seconds };
    const line = toolLine(s.name, s.input.trim(), s.result);
    // A lone tool that failed outright heads the box with what could not be done (decision 1014).
    const broke = s.failed === true && errorLabel(s.result, s.problem).broke;
    return { kind: "tool", running: s.running, failed: s.failed, waiting: s === lastTool && waiting, line: broke ? { ...line, failed: couldNot(line.asked) } : line };
  });
  const spin = spinLast && work.length > 0 && work[work.length - 1].running && !(waiting && work[work.length - 1] === lastTool);
  const label = workLabel(entries, live);
  const caret = (
    <span className={[open ? "step-caret is-open" : "step-caret", spin ? "step-caret-end" : ""].filter(Boolean).join(" ")}>
      <Icon name="caret" size={16} />
    </span>
  );
  return (
    <>
      {work.length > 0 && (
        <div className={open ? "steps work-box is-open" : "steps work-box"}>
          <button type="button" className={live && work[work.length - 1].running ? "step step-button work-head is-running" : "step step-button work-head"} aria-expanded={open} role={spin ? "status" : undefined} onClick={() => setOpen((o) => !o)}>
            {spin ? <SpinMark size={20} /> : caret}
            <span className="step-label">{label}</span>
            {spin && caret}
          </button>
          {open && (
            <div className="work-body">
              {shown.map((r, i) =>
                r.kind === "said" ? (
                  <p key={i} className="work-said">
                    {r.text}
                  </p>
                ) : r.step.kind === "thinking" ? (
                  <ThinkingStep key={i} step={r.step} defaultOpen />
                ) : (
                  <ToolStep key={r.step.id || i} step={r.step} />
                ),
              )}
              <RouteLine route={route} onHow={chatId !== "" && turnId ? () => openInspector(chatId, turnId, "auto") : undefined} />
            </div>
          )}
        </div>
      )}
      <StepCards steps={cards} />
    </>
  );
}

/** The reply's last step is running on a line of its own, which can wear the turning mark. */
function spinsInline(item: Extract<Item, { kind: "reply" }>): boolean {
  const last = item.parts[item.parts.length - 1];
  if (!item.streaming || last?.kind !== "steps") return false;
  const step = last.steps[last.steps.length - 1];
  return step !== undefined && step.running && (step.kind === "thinking" || (!isArtifactCard(step) && !isSubagentsStep(step)));
}

/**
 * What the recovery buttons read of a reply's tool steps (decision 1014):
 * which failed, which of those failed outright, and why where the server
 * could say.
 */
function failedSteps(parts: Part[]): FailedStep[] {
  const out: FailedStep[] = [];
  for (const p of parts) {
    if (p.kind !== "steps") continue;
    for (const s of p.steps) {
      if (s.kind === "tool" && s.failed) out.push({ failed: true, broke: errorLabel(s.result, s.problem).broke, problem: s.problem });
    }
  }
  return out;
}

function Reply({ item, asked, done }: { item: Extract<Item, { kind: "reply" }>; asked?: AskedMessage; done: Thing[] }) {
  const { id: chatId = "" } = useParams();
  const wrong = useNotRight(chatId, item.turnId); // P27-01
  const text = item.parts
    .filter((p) => p.kind === "text")
    .map((p) => p.text)
    .join("\n\n");
  const empty = item.parts.length === 0;
  // A note last in a reply still running says it is waiting or connecting
  // again; it wears the turning mark on its line, as a running step does.
  const noteLast = item.streaming && item.parts[item.parts.length - 1]?.kind === "note";
  // P10-12: with no words yet, and nothing come or the model only thinking,
  // the mark at the foot rotates its words or sings (WaitLine.tsx), and the
  // thinking box keeps its own line without the mark.
  const waits = item.streaming && waitsAtFoot(item.parts);
  const inline = (spinsInline(item) || noteLast) && !waits;
  // P8-07: research offered on this turn, as the card in place of the reply or below it (ResearchOffer.tsx).
  const offer = useResearchOffer(chatId, item.turnId);
  const inPlace = useOfferedInPlace(chatId, offer);
  // P8-08: research the agent proposed in the middle of its reply: the reply
  // keeps its steps and words, and the card stands in place of the card's
  // own message (proposedWords.ts).
  const proposed = inPlace && offer?.proposed === true && !item.streaming;
  const parts = proposed ? withoutCardMessage(item.parts) : item.parts;
  readSaidChars();
  const gathered = gatherWork<Step>(parts, saidChars);
  const stepsLast = item.parts[item.parts.length - 1]?.kind === "steps";
  if (inPlace && offer && !item.streaming && !proposed) {
    return (
      <div className="reply" data-item={item.key}>
        <span className="offscreen">Keystone said: </span>
        <ResearchOfferReply chatId={chatId} offer={offer} />
        <RouteNotice route={item.route} />
      </div>
    );
  }
  const failed = { chatId, steps: failedSteps(item.parts), turnError: item.parts.some((p) => p.kind === "error"), asked };
  return (
    <div className="reply" aria-busy={item.streaming} data-item={item.key}>
      {/* Who is speaking, for a screen reader; the look says it by where the message sits. */}
      <span className="offscreen">Keystone said: </span>
      {parts.map((p, i) => {
        // The reply's one work box, at its first steps; later steps are in it, and only their cards are drawn in place.
        if (p.kind === "steps") {
          if (i !== gathered.at) return <StepCards key={i} steps={p.steps} />;
          return <Steps key={i} rows={gathered.rows} cards={p.steps} route={item.route} chatId={chatId} turnId={item.turnId} spinLast={inline && stepsLast} live={item.streaming && stepsLast} />;
        }
        if (p.kind === "text") {
          if (gathered.inBox.has(i)) return null; // a short line said between steps: in the box
          const last = i === item.parts.length - 1;
          return (
            <div key={i} className={item.streaming && last ? "reply-text is-streaming" : "reply-text"}>
              {/* A chart or a diagram in the reply is drawn (P9-04); a block still arriving is waited for. */}
              <InlineVisuals streaming={item.streaming && last}>
                <Markdown text={p.text} />
              </InlineVisuals>
            </div>
          );
        }
        if (p.kind === "note") {
          if (noteLast && i === item.parts.length - 1) {
            return (
              <p key={i} className="reply-note has-spin" role="status">
                <SpinMark size={20} />
                <span>{p.text}</span>
              </p>
            );
          }
          return (
            <p key={i} className="reply-note">
              {p.text}
            </p>
          );
        }
        if (p.kind === "task") return <TaskNote key={i} chatId={p.chatId} messageId={p.messageId} text={p.text} />;
        if (p.kind === "limit") {
          return (
            <div key={i} className="reply-limit" role="note">
              <Icon name="stop" size={16} />
              <span>{p.text}</span>
            </div>
          );
        }
        return (
          <div key={i} className="reply-error" role="alert">
            <Icon name="alert" size={18} />
            <span>{p.text}</span>
          </div>
        );
      })}
      {/* While the turn runs, the turning mark sits at the reply's foot. With
          nothing written yet it says so; after that the steps and the text
          say what is happening, and the mark only shows it is not done. When
          a running step is the last thing, the mark is on that step's line
          instead, so the working and its words are one line. */}
      {proposed && offer && <ResearchOfferReply chatId={chatId} offer={offer} />}
      {item.streaming && !inline && (waits ? <WaitSpinner /> : <ReplySpinner words={empty ? "Thinking" : undefined} />)}
      {/* On Auto: a notice when the local machine was passed over (P14-04, AutoParts.tsx). The model, the effort and the reason are in the work box and the turn's inspector. */}
      <RouteNotice route={item.route} />
      {!item.streaming && <DoneUnder things={done} turnId={item.turnId} />}
      {/* Under a reply whose run failed: Reconnect where a sign-in was refused, and Run again (decision 1014, ReplyRecovery.tsx). Nothing on any other reply. */}
      {!item.streaming && chatId !== "" && <ReplyRecovery {...failed} hasText={text !== ""} />}
      {!item.streaming && (text !== "" || item.turnId) && (
        <div className="reply-actions">
          {text !== "" && <CopyButton text={text} />}
          {text !== "" && chatId !== "" && <RunAgain {...failed} />}
          {chatId !== "" && item.pinId !== undefined && <PinButton chatId={chatId} messageId={item.pinId} />}
          {chatId !== "" && item.turnId && <InspectButton chatId={chatId} turnId={item.turnId} />}
          {chatId !== "" && item.turnId && <StrongerButton chatId={chatId} turnId={item.turnId} route={item.route} />}
          {chatId !== "" && item.turnId && wrong.button}
        </div>
      )}
      {!item.streaming && wrong.form}
      {!item.streaming && offer?.offer === "action" && <ResearchOfferBelow chatId={chatId} offer={offer} />}
    </div>
  );
}

// A reply, with the sources its web steps read, so each [n] in its text
// links to one (citations.tsx).
function CitedReply({ item, asked, done }: { item: Extract<Item, { kind: "reply" }>; asked?: AskedMessage; done: Thing[] }) {
  return (
    <CitationSources sources={sourcesOf(item.parts)}>
      <Reply item={item} asked={asked} done={done} />
    </CitationSources>
  );
}

// Under a message sent while a reply is being written, until the reply has
// read it: what will happen to it, and the two things the person can still
// do (P24, steering).
function WaitingLine({ chatId, waiting }: { chatId: string; waiting: Waiting }) {
  const change = canChange(waiting);
  return (
    <div className="said-waiting">
      <span role={waiting.problem ? "alert" : "status"}>{waitWords(waiting)}</span>
      {change && (
        <button type="button" className="said-waiting-act" title="Stop the reply and answer this" onClick={() => void sendNow(chatId, waiting.id)}>
          Send now
        </button>
      )}
      {(change || waiting.problem) && (
        <button type="button" className="said-waiting-act" onClick={() => void dropWaiting(chatId, waiting.id)}>
          Take back
        </button>
      )}
    </div>
  );
}

// A person's message: a bubble on the right, with Copy and Pin under it. On a
// phone they wait for a tap on the bubble, and a second tap hides them again
// (P10-07, decision 0612); a tap on a file or a link in it only opens that.
function Said({ chatId, item, known }: { chatId: string; item: Extract<Item, { kind: "user" }>; known: ReturnType<typeof useChatUploads> }) {
  const narrow = useNarrow();
  const [tapped, setTapped] = useState(false);
  const acts = chatId !== "" && item.id !== undefined;
  const tappable = narrow && acts;
  function tap(e: MouseEvent<HTMLDivElement>) {
    if ((e.target as HTMLElement).closest("a, button")) return;
    setTapped((t) => !t);
  }
  function key(e: KeyboardEvent<HTMLDivElement>) {
    if (e.target !== e.currentTarget || (e.key !== "Enter" && e.key !== " ")) return;
    e.preventDefault();
    setTapped((t) => !t);
  }
  return (
    <div className={["said-wrap", item.waiting ? "is-waiting" : "", narrow ? "is-phone" : "", tapped ? "is-shown" : ""].filter(Boolean).join(" ")} data-item={item.key}>
      <div className="said" role={tappable ? "button" : undefined} tabIndex={tappable ? 0 : undefined} aria-expanded={tappable ? tapped : undefined} onClick={tappable ? tap : undefined} onKeyDown={tappable ? key : undefined}>
        <span className="offscreen">You said: </span>
        <SaidMedia chatId={chatId} blocks={item.blocks} files={item.files} known={known} />
        {item.text}
      </div>
      {item.waiting && <WaitingLine chatId={chatId} waiting={item.waiting} />}
      {item.located && <LocationMark title={item.place} />}
      {acts && <SaidActions chatId={chatId} messageId={item.id!} text={item.text} phone={narrow} tapped={tapped} />}
    </div>
  );
}

/** Every message on the current branch, oldest first, then a reply still arriving. */
export function Conversation({ items }: { items: Item[] }) {
  const { id: chatId = "" } = useParams();
  const done = useDoneIn(chatId); // what its replies did, with Undo (P23-02)
  const known = useChatUploads(chatId); // the chat's uploads and the notices on its replies (P9-02)
  // A reply is said to a screen reader once, when it is done, not as each
  // word arrives: the hidden status line says "Keystone replied" (announce.ts).
  const streaming = items.some((i) => i.kind === "reply" && i.streaming);
  const was = useRef({ chatId, streaming });
  useEffect(() => {
    if (was.current.chatId === chatId && was.current.streaming && !streaming) announce("Keystone replied");
    was.current = { chatId, streaming };
  }, [chatId, streaming]);
  return (
    <div className="conversation">
      {items.map((item, i) => {
        if (item.kind === "user") return <Said key={item.key} chatId={chatId} item={item} known={known} />;
        // The message this reply answered, for Run again (decision 1014).
        const before = items[i - 1];
        const asked: AskedMessage | undefined = before?.kind === "user" ? { text: before.text, files: before.files.length } : undefined;
        return (
          <Fragment key={item.key}>
            <ReplyNotices notices={known.notices.filter((n) => item.turnId !== undefined && n.turn_id === item.turnId)} />
            <CitedReply item={item} asked={asked} done={done} />
          </Fragment>
        );
      })}
    </div>
  );
}
