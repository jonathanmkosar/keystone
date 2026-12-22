import { useCallback, useEffect, useRef, useState, type FormEvent, type KeyboardEvent, type MouseEvent, type ReactNode } from "react";
import { AttachButton, AttachChips, useAttachments } from "./Attachments";
import { composerExpanded, phonePlaceholder } from "./composerSheet";
import { DictationButton, DictationStatus, useDictation } from "./DictationControls";
import { Icon } from "./Icon";
import { LocationButton, LocationChip, useLocation } from "./LocationControl";
import type { SentPosition } from "./location";
import { mayTakeFocus, Sheet, useNarrow } from "./PhoneSheet";
import { PlusMenu } from "./PlusMenu";
import { VoiceButton, VoicePanel, useVoiceMode } from "./VoiceControls"; // P10-02: voice mode
import "./composer-pill.css";
import { loadWaitSettings, wakeWaitSound } from "./WaitLine"; // P10-12: the send wakes the waiting tune

// How long after the focus leaves the phone's composer it folds back into
// its idle pill (P10-07, decision 0610): long enough for a tap's click to land
// on the button it began on, and for the focus to come back from a sheet.
const foldAfter = 120;

/**
 * The box a message is written in. Enter sends, and Shift with Enter makes a
 * new line. While a reply is arriving the send button is a stop button.
 *
 * On a wide screen it is one pill (the owner's canvas, decision 1012): a
 * round +, the box, the microphone and a round send button. Everything else
 * is a row of the menu the + opens (PlusMenu.tsx), and what is switched on
 * for the next message shows as a chip inside the composer.
 */
export function Composer({
  placeholder = phonePlaceholder,
  busy,
  joins = false,
  stopping = false,
  focusKey,
  initial = "",
  fill,
  onSend,
  onStop,
  beside,
  settings,
  model,
  chips,
}: {
  /** What the empty box says on a wide screen, when it is not "Message Keystone"; a phone always says that. */
  placeholder?: string;
  /** A reply is arriving: the button stops it while the box is empty. */
  busy: boolean;
  /** A message sent meanwhile joins that reply, so what is typed can be sent (P24, steering). */
  joins?: boolean;
  stopping?: boolean;
  /** When this changes the box takes the focus: the chat that was opened. */
  focusKey?: string;
  /** What the box holds at first: a message that could not be sent. */
  initial?: string;
  /**
   * Words a quick button puts in the box for the person to finish (P10-21).
   * Each new n puts text into the box when it is empty, never over what was
   * typed, and gives the box the focus, on a phone too: it was a press.
   */
  fill?: { text: string; n: number };
  /** The message, the files to upload with it (P9-02), and the rounded location that goes with it alone (P10-06). */
  onSend: (text: string, files: File[], location?: SentPosition) => void;
  onStop?: () => void;
  /** What goes with the message: attaching a chat, and research. Rows of the + menu, and of the + sheet on a phone. */
  beside?: ReactNode;
  /** What the chat answers with: its connectors and its style. Rows under a rule in the + menu, and of the + sheet on a phone. */
  settings?: ReactNode;
  /** The model picker: the last row of the + menu, and on a phone the chip beside the +. */
  model?: ReactNode;
  /** Drawn inside a wide screen's composer, over the box: the chats attached, and research while it is on. */
  chips?: ReactNode;
}) {
  const [text, setText] = useState(initial);
  const area = useRef<HTMLTextAreaElement>(null);
  const narrow = useNarrow(); // a phone: the + sheet (decision 0590)
  const [sheet, setSheet] = useState(false);
  const plus = useRef<HTMLButtonElement>(null);
  const closeSheet = useCallback(() => setSheet(false), []);
  const attach = useAttachments(); // the files that go with the message (P9-02, Attachments.tsx)
  const dictation = useDictation(area, text, setText); // speech into the box, never sent by itself (P10-01, DictationControls.tsx)
  const location = useLocation(); // the position that goes with the next message only, on a tap (P10-06, LocationControl.tsx)
  const voice = useVoiceMode(area, text, setText, { busy, send: () => send(), quiet: () => void dictation.escape() }); // a spoken conversation, sent by send() below (P10-02, VoiceControls.tsx)

  // A phone: one pill row while idle, the card once focused or holding
  // anything (P10-07, decision 0610). The focus counts while it is anywhere
  // in the composer's React tree, so in a sheet it opened too: React's focus
  // events come up through the sheet's portal. Leaving folds it a moment later.
  const [focusIn, setFocusIn] = useState(false);
  const fold = useRef<number | undefined>(undefined);
  useEffect(() => () => window.clearTimeout(fold.current), []);
  const phase = dictation.view?.phase;
  // A location waiting to be sent, being found, or refused counts as something held (P10-06), so its chip or its words show.
  const held = attach.files.length + (location.place || location.asking || location.problem ? 1 : 0);
  const expanded = !narrow || composerExpanded({ focused: focusIn, text, files: held, dictating: (phase !== undefined && phase !== "idle") || voice.on });

  function focused() {
    window.clearTimeout(fold.current);
    setFocusIn(true);
  }

  function left() {
    window.clearTimeout(fold.current);
    fold.current = window.setTimeout(() => setFocusIn(false), foldAfter);
  }

  // A press on the row's buttons leaves the focus in the box, so the
  // phone's keyboard stays up while the message is still being written (the
  // send itself then puts it down). Only a press on the row itself: a
  // sheet's boxes, drawn elsewhere in the page, take the focus.
  function keepFocus(e: MouseEvent<HTMLDivElement>) {
    if (document.activeElement === area.current && e.currentTarget.contains(e.target as Node)) e.preventDefault();
  }

  // The box grows with what is typed, up to the limit the stylesheet sets.
  // The height is set through the element, which the content security policy
  // allows; it refuses only a style written into the markup.
  useEffect(() => {
    const el = area.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${el.scrollHeight}px`;
  }, [text, expanded]);

  // On a phone nothing takes the focus by itself: its keyboard would rise
  // over the chat that was opened.
  useEffect(() => {
    if (mayTakeFocus()) area.current?.focus();
  }, [focusKey]);

  // A quick button's starter (P10-21): into an empty box, the caret at its end.
  const filled = useRef(fill?.n ?? 0);
  useEffect(() => {
    if (!fill || fill.n === filled.current) return;
    filled.current = fill.n;
    const el = area.current;
    const starter = el && el.value.trim() === "" ? fill.text : null;
    if (starter !== null) setText(starter);
    el?.focus();
    // After the box holds the words, so the caret is past them.
    const later = window.setTimeout(() => el?.setSelectionRange(el.value.length, el.value.length), 0);
    return () => window.clearTimeout(later);
  }, [fill]);

  const ready = (text.trim() !== "" || attach.files.length > 0) && (!busy || joins);

  // P10-12: the waiting line's settings are read before the first send.
  useEffect(() => loadWaitSettings(), []);

  function send() {
    // While dictation listens, Send and Enter finish the transcript for the
    // person to review, and nothing is sent (P10-01).
    if (dictation.holdsSend()) return;
    if (!ready) return;
    wakeWaitSound(); // P10-12: the send is the gesture the tune may start from
    onSend(text.trim(), attach.files, location.take());
    setText("");
    attach.clear();
    // On a phone the keyboard goes down once the message is sent, so the
    // reply has the screen (the owner, November 29, 2026). A computer keeps
    // the focus in the box for the next message.
    if (!mayTakeFocus()) area.current?.blur();
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    send();
  }

  function keyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (e.key === "Escape" && dictation.escape()) {
      e.preventDefault(); // Escape stops dictation (P10-01)
      return;
    }
    // Enter while a word is being composed, as in Japanese, picks the word.
    if (e.key !== "Enter" || e.shiftKey || e.nativeEvent.isComposing) return;
    e.preventDefault();
    send();
  }

  const sendButton = busy && !(joins && ready) ? (
    <button type="button" className="send-button is-stop" aria-label="Stop the reply" title="Stop" disabled={stopping || !onStop} onClick={onStop}>
      <Icon name="stop" />
    </button>
  ) : (
    <button type="submit" className="send-button" aria-label={busy ? "Send into this reply" : "Send"} title={busy ? "Send into this reply" : "Send"} disabled={!ready}>
      <Icon name="send" />
    </button>
  );

  const formClass = ["composer", attach.dragging ? "is-dropping" : "", narrow ? "is-phone" : "is-pill", expanded ? "" : "is-idle"].filter(Boolean).join(" ");

  return (
    <form className={formClass} onSubmit={submit} onFocus={narrow ? focused : undefined} onBlur={narrow ? left : undefined} {...attach.dropProps}>
      <AttachChips attach={attach} />
      <LocationChip location={location} />
      {!narrow && <div className="composer-chips">{chips}</div>}
      <VoicePanel voice={voice} />
      <label className="offscreen" htmlFor="composer-message">
        Message
      </label>
      <textarea
        id="composer-message"
        ref={area}
        className="composer-text"
        rows={1}
        placeholder={narrow ? phonePlaceholder : placeholder}
        title={narrow ? undefined : "Enter to send, Shift and Enter for a new line"}
        value={text}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={keyDown}
      />
      <DictationStatus dictation={dictation} />
      {narrow ? (
        // A phone: a round +, the model's chip, the microphone and a round
        // send button; everything else is a row of the sheet the + opens.
        // Idle, the row and the box are one pill and the chip waits
        // (phone-sheet.css); the box is the same element in both, so the
        // focus stays in it as the composer changes shape.
        <div className="composer-row is-phone" onMouseDown={keepFocus}>
          <button ref={plus} type="button" className="plus-button" aria-label="Add files, chats and tools" aria-haspopup="dialog" aria-expanded={sheet} title="Add files, chats and tools" onClick={() => setSheet((s) => !s)}>
            <Icon name="plus" size={20} />
          </button>
          {model}
          <DictationButton dictation={dictation} />
          <VoiceButton voice={voice} />
          {sendButton}
          <Sheet open={sheet} label="Add to your message" onClose={closeSheet} opener={plus}>
            <AttachButton attach={attach} />
            <LocationButton location={location} />
            {beside}
            {settings}
          </Sheet>
        </div>
      ) : (
        // A wide screen: the +, the box, the microphone and send are one
        // line (composer-pill.css places the box between them), and the +
        // opens a menu of everything else.
        <div className="composer-row is-pill">
          <PlusMenu>
            <AttachButton attach={attach} />
            <LocationButton location={location} />
            {beside}
            <hr className="plus-menu-rule" />
            {settings}
            {model}
          </PlusMenu>
          <DictationButton dictation={dictation} />
          <VoiceButton voice={voice} />
          {sendButton}
        </div>
      )}
    </form>
  );
}
