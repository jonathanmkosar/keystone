// Signing in from the chat (P10-10): browser_sign_in's cards, drawn under
// the reply as the approval cards are. The sign-in card asks for the site's
// user name and password with the page's own inputs (autocomplete username
// and current-password, so a phone's keyboard and a password manager fill
// them; 16px, so a phone does not zoom), with Remember for the agent on;
// the code card asks for a one-time code; the check card opens the sign-in
// view (SignInView.tsx) over the chat for what Keystone does not do. Sign
// in posts to Keystone's own route and nowhere else, and the inputs are
// emptied at once. Built from the tokens and the approval card's look, with
// no mockup: provisional on the agent mockups (P1-05). The words and the
// answers are in signInCardWords.ts, with the tests.

import { useEffect, useId, useRef, useState, useSyncExternalStore, type FormEvent, type ReactNode } from "react";
import { ApiError } from "./api";
import { answerCard, refusedUsername } from "./signInCardCalls";
import { cardWords, codeAnswer, onSignInRequest, settledWords, signInAnswer, type SignInAnswer, type SignInRequest } from "./signInCardWords";
import { openSignIn } from "./signInCalls";
import { said } from "./SettingsParts";
import { SignInView } from "./SignInView";
import { onEnd } from "./turns";
import "./approval.css";
import "./signin-cards.css";

const byChat = new Map<string, Map<string, SignInRequest>>();
const shots = new Map<string, SignInRequest[]>();
const listeners = new Set<() => void>();
const none: SignInRequest[] = [];

function put(r: SignInRequest) {
  const kept = byChat.get(r.chat_id) ?? new Map<string, SignInRequest>();
  const had = kept.get(r.id);
  // A replayed pending event never undoes a card's end.
  if (had && had.status !== "pending" && r.status === "pending") return;
  kept.set(r.id, r);
  byChat.set(r.chat_id, kept);
  shots.set(r.chat_id, [...kept.values()]);
  for (const l of listeners) l();
}

onSignInRequest(put);
onEnd((chatId) => {
  if (!byChat.delete(chatId)) return;
  shots.delete(chatId);
  for (const l of listeners) l();
});

function subscribe(fn: () => void): () => void {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

function useCards(chatId: string): SignInRequest[] {
  return useSyncExternalStore(subscribe, () => shots.get(chatId) ?? none);
}

/** What an answer that did not reach Keystone says. */
function failedWords(e: unknown): string {
  if (e instanceof ApiError && e.status === 409) return cardWords.gone;
  if (e instanceof ApiError && e.kind === "signed-out") return cardWords.signedOut;
  return said(e, cardWords.failed);
}

/** Sends an answer; on success the card waits for the server's event to say it is answered. */
function useAnswer(r: SignInRequest) {
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const [sent, setSent] = useState(false);
  async function send(body: SignInAnswer | string): Promise<boolean> {
    if (typeof body === "string") {
      setProblem(body);
      return false;
    }
    setBusy(true);
    setProblem("");
    try {
      await answerCard(r, body);
      setSent(true);
      return true;
    } catch (e) {
      setProblem(failedWords(e));
      return false;
    } finally {
      setBusy(false);
    }
  }
  return { busy, problem, sent, send, setProblem };
}

function Shell({ r, title, why, children, problem }: { r: SignInRequest; title: string; why: string; children: ReactNode; problem: string }) {
  const pending = r.status === "pending";
  return (
    <section className={pending ? "approval sic" : "approval sic is-answered"} aria-label={title}>
      <div className="approval-head">
        <span className="approval-title">{title}</span>
        <span className="approval-why">{why}</span>
      </div>
      {pending ? (
        children
      ) : (
        <p className="approval-state" role="status">
          {settledWords(r)}
        </p>
      )}
      {pending && problem && (
        <p className="approval-problem" role="alert">
          {problem}
        </p>
      )}
    </section>
  );
}

function SignInCard({ r }: { r: SignInRequest }) {
  const id = useId();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [show, setShow] = useState(false);
  const [remember, setRemember] = useState(true);
  const { busy, problem, sent, send } = useAnswer(r);
  const passBox = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!r.refused || r.status !== "pending") return;
    let live = true;
    refusedUsername(r)
      .then((u) => {
        if (live && u) {
          setUsername(u);
          passBox.current?.focus();
        }
      })
      .catch(() => {
        // The person types it again.
      });
    return () => {
      live = false;
    };
  }, [r.id]);

  async function submit(e: FormEvent) {
    e.preventDefault();
    const ok = await send(signInAnswer(r.id, username, password, remember));
    if (ok) setPassword(""); // held no longer than it took to send
  }

  return (
    <Shell r={r} title={cardWords.signInTitle(r.site)} why={cardWords.signInWhy(r.site)} problem={problem}>
      {r.refused && (
        <p className="sic-refused" role="alert">
          {cardWords.refused(r.site)}
        </p>
      )}
      {sent ? (
        <p className="approval-state" role="status">
          {cardWords.sending}
        </p>
      ) : (
        <form className="sic-form" method="post" action="#" onSubmit={(e) => void submit(e)}>
          <label className="sic-label" htmlFor={`${id}-user`}>
            {cardWords.username}
          </label>
          <input
            id={`${id}-user`}
            className="input sic-input"
            type="text"
            name="username"
            autoComplete="username"
            autoCapitalize="off"
            autoCorrect="off"
            spellCheck={false}
            value={username}
            disabled={busy}
            onChange={(e) => setUsername(e.target.value)}
          />
          <label className="sic-label" htmlFor={`${id}-pass`}>
            {cardWords.password}
          </label>
          <span className="sic-pass">
            <input
              ref={passBox}
              id={`${id}-pass`}
              className="input sic-input"
              type={show ? "text" : "password"}
              name="password"
              autoComplete="current-password"
              autoCapitalize="off"
              autoCorrect="off"
              spellCheck={false}
              value={password}
              disabled={busy}
              onChange={(e) => setPassword(e.target.value)}
            />
            <button type="button" className="sic-show" aria-pressed={show} onClick={() => setShow((s) => !s)}>
              {show ? cardWords.hide : cardWords.show}
            </button>
          </span>
          <label className="sic-remember">
            <input type="checkbox" checked={remember} disabled={busy} onChange={(e) => setRemember(e.target.checked)} />
            {cardWords.remember}
          </label>
          <p className="sic-hint">{cardWords.rememberHint}</p>
          <div className="approval-actions">
            <button type="submit" className="button button-primary approval-button" disabled={busy}>
              {cardWords.signIn}
            </button>
            <button type="button" className="approval-later" disabled={busy} onClick={() => void send({ request: r.id, not_now: true })}>
              {cardWords.notNow}
            </button>
          </div>
        </form>
      )}
    </Shell>
  );
}

function CodeCard({ r }: { r: SignInRequest }) {
  const id = useId();
  const [code, setCode] = useState("");
  const { busy, problem, sent, send } = useAnswer(r);
  async function submit(e: FormEvent) {
    e.preventDefault();
    const ok = await send(codeAnswer(r.id, code));
    if (ok) setCode("");
  }
  return (
    <Shell r={r} title={cardWords.codeTitle(r.site)} why={cardWords.codeWhy} problem={problem}>
      {r.refused && (
        <p className="sic-refused" role="alert">
          {cardWords.codeAgain}
        </p>
      )}
      {sent ? (
        <p className="approval-state" role="status">
          {cardWords.sending}
        </p>
      ) : (
        <form className="sic-form" method="post" action="#" onSubmit={(e) => void submit(e)}>
          <label className="sic-label" htmlFor={`${id}-code`}>
            {cardWords.code}
          </label>
          <input
            id={`${id}-code`}
            className="input sic-input sic-code"
            type="text"
            name="one-time-code"
            autoComplete="one-time-code"
            inputMode="numeric"
            autoCapitalize="off"
            autoCorrect="off"
            spellCheck={false}
            maxLength={32}
            value={code}
            disabled={busy}
            onChange={(e) => setCode(e.target.value)}
          />
          <div className="approval-actions">
            <button type="submit" className="button button-primary approval-button" disabled={busy}>
              {cardWords.sendCode}
            </button>
            <button type="button" className="approval-later" disabled={busy} onClick={() => void send({ request: r.id, not_now: true })}>
              {cardWords.notNow}
            </button>
          </div>
        </form>
      )}
    </Shell>
  );
}

function CheckCard({ r }: { r: SignInRequest }) {
  const { busy, problem, sent, send, setProblem } = useAnswer(r);
  const [viewing, setViewing] = useState(false);
  const [opening, setOpening] = useState(false);

  async function open() {
    if (!r.site_id) return;
    setOpening(true);
    setProblem("");
    try {
      await openSignIn(r.site_id);
      setViewing(true);
    } catch (e) {
      setProblem(failedWords(e));
    } finally {
      setOpening(false);
    }
  }

  return (
    <Shell r={r} title={cardWords.checkTitle(r.site)} why={cardWords.checkWhy} problem={problem}>
      {sent ? (
        <p className="approval-state" role="status">
          {cardWords.sending}
        </p>
      ) : (
        <div className="approval-actions">
          <button type="button" className="button button-primary approval-button" disabled={busy || opening || !r.site_id} onClick={() => void open()}>
            {cardWords.openView}
          </button>
          <button type="button" className="button" disabled={busy || opening} onClick={() => void send({ request: r.id, done: true })}>
            {cardWords.done}
          </button>
          <button type="button" className="approval-later" disabled={busy || opening} onClick={() => void send({ request: r.id, not_now: true })}>
            {cardWords.notNow}
          </button>
        </div>
      )}
      {viewing && (
        <SignInView
          domain={r.site}
          onSignedOut={() => {
            setViewing(false);
            setProblem(cardWords.signedOut);
          }}
          onClosed={(said) => {
            setViewing(false);
            setProblem(said);
          }}
          onFinished={(keep) => {
            if (keep) void send({ request: r.id, done: true });
          }}
        />
      )}
    </Shell>
  );
}

/** browser_sign_in's cards of the chat's turn, under its reply. Nothing when there are none. */
export function SignInCards({ chatId }: { chatId: string }) {
  const list = useCards(chatId);
  if (list.length === 0) return null;
  return (
    <div className="approvals sics">
      {list.map((r) => (r.card === "sign_in" ? <SignInCard key={r.id} r={r} /> : r.card === "code" ? <CodeCard key={r.id} r={r} /> : <CheckCard key={r.id} r={r} />))}
    </div>
  );
}
