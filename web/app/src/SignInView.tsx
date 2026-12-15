// The sign-in view (P10-09): a person's page over Settings, never a tool.
// It shows the agent's browser as a screenshot that refreshes about twice a
// second, and hands the person's own clicks, wheel and keys to the page with
// each poll, in order. The person signs in as they would anywhere; nothing
// they type is kept here beyond the next poll, or written anywhere. Done
// keeps the sign-in, Cancel throws it away, and the server closes the view
// by itself after agents.browser_signin_idle with nothing done.
//
// Built from the tokens, with no mockup: provisional on the agent mockups
// (P1-05). The words and the events are in signInWords.ts, with the tests.

import { useEffect, useRef, useState } from "react";
import { ApiError } from "./api";
import { finishSignIn, pollSignIn } from "./signInCalls";
import { clickEvent, idleWords, keptWords, keyEvent, pollMs, shotPath, takeBatch, textEvents, wheelEvent, words, type Closed, type Frame, type InputEvent } from "./signInWords";
import "./signin.css";

type Props = {
  domain: string;
  onClosed: (said: string) => void;
  onSignedOut: () => void;
  /** P10-10: told Done (keep) or Cancel once the server closed the view, before onClosed. */
  onFinished?: (keep: boolean) => void;
};

export function SignInView({ domain, onClosed, onSignedOut, onFinished }: Props) {
  const [frame, setFrame] = useState<Frame | null>(null);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const queue = useRef<InputEvent[]>([]);
  const screen = useRef<HTMLDivElement>(null);
  const img = useRef<HTMLImageElement>(null);
  const doneButton = useRef<HTMLButtonElement>(null);
  // The typing box: a phone opens its keyboard only for a field, never for
  // the screenshot, so every key goes through this box and on to the page.
  // It is emptied as soon as it takes anything, so it never holds what was
  // typed (a password field, so a phone's keyboard learns nothing from it).
  const typer = useRef<HTMLInputElement>(null);
  const composing = useRef(false);

  function send(ev: InputEvent | null) {
    if (ev) queue.current.push(ev);
  }

  function flushTyper() {
    const el = typer.current;
    if (!el || composing.current || el.value === "") return;
    for (const ev of textEvents(el.value)) queue.current.push(ev);
    el.value = "";
  }
  const size = useRef({ width: 1280, height: 800 });
  const closing = useRef(false);
  const done = useRef(onClosed);
  done.current = onClosed;
  const signedOut = useRef(onSignedOut);
  signedOut.current = onSignedOut;

  // The poll: one at a time, about twice a second, carrying what waits.
  useEffect(() => {
    let live = true;
    let timer: ReturnType<typeof setTimeout> | undefined;
    async function tick() {
      if (!live || closing.current) return;
      try {
        const f = await pollSignIn(takeBatch(queue.current));
        if (!live) return;
        if (!f.open) {
          done.current(f.closed === "idle" ? words.closedIdle : words.closedOther);
          return;
        }
        if (f.width && f.height) size.current = { width: f.width, height: f.height };
        setFrame(f);
        setProblem("");
      } catch (e) {
        if (!live) return;
        if (e instanceof ApiError && e.kind === "signed-out") {
          signedOut.current();
          return;
        }
        setProblem("The agent's browser did not answer. It tries again.");
      }
      timer = setTimeout(tick, pollMs);
    }
    void tick();
    typer.current?.focus();
    return () => {
      live = false;
      if (timer) clearTimeout(timer);
      queue.current.length = 0;
    };
  }, []);

  function box() {
    const r = img.current?.getBoundingClientRect();
    return r ? { left: r.left, top: r.top, width: r.width, height: r.height } : { left: 0, top: 0, width: 0, height: 0 };
  }

  async function finish(keep: boolean) {
    if (busy) return;
    setBusy(true);
    closing.current = true;
    queue.current.length = 0;
    try {
      const c: Closed = await finishSignIn(keep);
      onFinished?.(keep); // P10-10: the check card answers Done
      onClosed(keep ? keptWords(c) : "Cancelled. Nothing of that sign-in was kept.");
    } catch (e) {
      if (e instanceof ApiError && e.kind === "signed-out") onSignedOut();
      else if (e instanceof ApiError && e.code === "no_view") onClosed(words.closedOther);
      else {
        closing.current = false;
        setProblem(keep ? "The sign-in could not be kept. Try Done again, or Cancel." : "The view could not be closed. Try again.");
      }
    } finally {
      setBusy(false);
    }
  }

  const idle = idleWords(frame?.idle_ms);
  return (
    <div className="signin-backdrop" role="dialog" aria-modal="true" aria-labelledby="signin-title">
      <div className="signin">
        <header className="signin-head">
          <div className="signin-titles">
            <h2 id="signin-title" className="signin-title">
              {words.viewTitle(domain)}
            </h2>
            <p className="signin-note">{words.viewNote}</p>
          </div>
          <div className="signin-actions">
            <button ref={doneButton} type="button" className="button button-primary" disabled={busy || !frame} onClick={() => void finish(true)}>
              {words.done}
            </button>
            <button type="button" className="button" disabled={busy} onClick={() => void finish(false)}>
              {words.cancel}
            </button>
          </div>
        </header>
        {frame?.url && (
          <p className="signin-address" title={frame.url}>
            {frame.url}
          </p>
        )}
        <div
          ref={screen}
          className="signin-screen"
          tabIndex={0}
          aria-label={`The agent's browser, showing ${frame?.title || domain}. Click on it to use the page, then type. Escape leaves it.`}
          onKeyDown={(e) => {
            if (e.key === "Escape") {
              // Escape leaves the page for Done and Cancel; it is not sent.
              doneButton.current?.focus();
              return;
            }
            const ev = keyEvent({ key: e.key, code: e.code, shiftKey: e.shiftKey, ctrlKey: e.ctrlKey, altKey: e.altKey, metaKey: e.metaKey, isComposing: e.nativeEvent.isComposing });
            if (!ev) return;
            e.preventDefault();
            queue.current.push(ev);
          }}
          onClick={(e) => {
            const ev = clickEvent(e.clientX, e.clientY, box(), size.current.width, size.current.height);
            if (ev) queue.current.push(ev);
            // Then the typing box, so a phone opens its keyboard for the field just tapped.
            typer.current?.focus({ preventScroll: true });
          }}
          onWheel={(e) => {
            const ev = wheelEvent(e.clientX, e.clientY, e.deltaX, e.deltaY, box(), size.current.width, size.current.height);
            if (ev) queue.current.push(ev);
          }}
        >
          {shotPath(frame?.shot) ? <img ref={img} src={shotPath(frame?.shot)} alt="" draggable={false} /> : <p className="signin-waiting">{words.waiting}</p>}
        </div>
        <div className="signin-type">
          <label className="signin-type-label" htmlFor="signin-typer">
            {words.typeLabel}
          </label>
          <input
            ref={typer}
            id="signin-typer"
            className="input signin-typer"
            type="password"
            name="keystone-signin-relay"
            autoComplete="off"
            autoCorrect="off"
            autoCapitalize="off"
            spellCheck={false}
            enterKeyHint="send"
            aria-describedby="signin-type-hint"
            onKeyDown={(e) => {
              if (e.key === "Escape") {
                doneButton.current?.focus();
                return;
              }
              if (composing.current || e.nativeEvent.isComposing) return;
              // A phone's keyboard gives its characters as input, with a keydown
              // of no name ("Unidentified"), which keyEvent leaves to onInput. A
              // real keyboard's keys are sent here, and kept out of the box.
              const ev = keyEvent({ key: e.key, code: e.code, shiftKey: e.shiftKey, ctrlKey: e.ctrlKey, altKey: e.altKey, metaKey: e.metaKey });
              if (!ev) return;
              e.preventDefault();
              send(ev);
            }}
            onInput={flushTyper}
            onCompositionStart={() => {
              composing.current = true;
            }}
            onCompositionEnd={() => {
              composing.current = false;
              flushTyper();
            }}
            onBlur={flushTyper}
          />
          <div className="signin-keys">
            <button type="button" className="button" onClick={() => { send({ type: "key", key: "Tab", code: "Tab" }); typer.current?.focus(); }}>
              {words.tab}
            </button>
            <button type="button" className="button" aria-label={words.backspace} onClick={() => { send({ type: "key", key: "Backspace", code: "Backspace" }); typer.current?.focus(); }}>
              ⌫
            </button>
            <button type="button" className="button" onClick={() => { send({ type: "key", key: "Enter", code: "Enter" }); typer.current?.focus(); }}>
              {words.enter}
            </button>
          </div>
          <p id="signin-type-hint" className="signin-type-hint">
            {words.typeHint}
          </p>
        </div>
        <p className="signin-foot" role="status">
          {problem || idle}
        </p>
      </div>
    </div>
  );
}
