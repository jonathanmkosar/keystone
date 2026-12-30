import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { ApiError, createChat, openChat, type Message, type ModelChoice, type Person } from "./api";
import { Approvals } from "./Approval";
import { ArtifactPanel } from "./ArtifactPanel";
import { AttachChatRow, AttachedChats } from "./AttachedChats";
import { titleOf, useChats } from "./chats";
import { Composer } from "./Composer";
import { applyNewChatConnectors, ConnectorMenu } from "./ConnectorMenu";
import { Conversation } from "./Conversation";
import { Icon } from "./Icon";
import { ImportedNote } from "./Imported";
import { Inspector } from "./Inspector";
import { IncognitoMark, setNewChatIncognito, useNewChatIncognito } from "./Incognito";
import { composerNote, partOfDay, phoneGreeting, type Answerer } from "./composerSheet";
import { useNarrow } from "./PhoneSheet";
import { createIncognitoChat } from "./memoryCalls";
import { layout } from "./layout";
import { Arch } from "./Mark";
import { OperationsNotice } from "./OperationsNotice";
import { WaymarksNotice } from "./WaymarksNotice";
import { ResearchCards, ResearchChip, ResearchControl, ResearchHint } from "./Research";
import { newChatKey as researchKey, sendAsResearch } from "./researchCalls";
import { Tasks } from "./Tasks";
import { ModelPicker } from "./ModelPicker";
import { adoptNewChatPick, newChatKey, takePick, useShownChoice } from "./modelPicks";
import { applyNewChatStyle, StylePicker } from "./StylePicker";
import { applyNewChatThinking } from "./ThinkingPicker"; // the thinking levels are in the model menu (P10-19)
import { isActive, join, leftWaiting, onTakenBack, send, settle, steer, stop, useLive } from "./turns";
import { messageWith } from "./uploads";
import type { SentPosition } from "./location";
import "./LocationRequests"; // P10-08: answers get_location's requests on the streams this page reads
import { Suggestions } from "./Suggestions"; // P10-21: the quick buttons under the new chat's composer
import { ArchivedNote } from "./ChatMenu"; // P10-15: the chat's menu, find and outline
import { FindBar } from "./FindBar";
import { Outline } from "./Outline";
import { MoneyCard } from "./MoneyCard";
import { TodayCard } from "./Today";
import { InView } from "./ViewGuard"; // P15-04: what a view the person lacks owns is not drawn

/** New chat: the greeting over a composer. The first message makes the chat. */
export function Start({ person }: { person: Person }) {
  const navigate = useNavigate();
  const { put, lost } = useChats();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  // A message that could not be sent goes back into the box.
  const [unsent, setUnsent] = useState({ text: "", tries: 0 });
  // P6-07: a chat that keeps no record. Its switch is in the header: a pill
  // on a wide screen (decision 1012), a round button on a phone (P10-07). So
  // it is held outside this screen; leaving the screen turns it off, as it
  // always has.
  const incognito = useNewChatIncognito();
  useEffect(() => () => setNewChatIncognito(false), []);
  const narrow = useNarrow(); // a phone: the greeting in the free space, the composer at the foot (P10-07)
  const part = partOfDay();
  // P10-21: a quick button's starter for the composer, counted so the same one can be pressed twice.
  const [fill, setFill] = useState({ text: "", n: 0 });
  const compose = useCallback((text: string) => setFill((f) => ({ text, n: f.n + 1 })), []);
  // What will answer the first message, for the line under the composer: the model picker reads it (decision 1012).
  const shown = useShownChoice(newChatKey(person.id), undefined);
  // The quick buttons: under the composer on a wide screen, over it on a phone, where the composer is at the foot.
  const quick = <Suggestions personId={person.id} incognito={incognito} onCompose={compose} onProblem={setProblem} />;

  async function begin(text: string, files: File[], location?: SentPosition) {
    setBusy(true);
    setProblem("");
    try {
      const made = incognito ? await createIncognitoChat() : await createChat();
      put(made.chat, true);
      await applyNewChatConnectors(person.id, made.chat.id); // the tools menu's switches (P7-04)
      await applyNewChatStyle(person.id, made.chat.id); // the style picker's pick (P9-05)
      await applyNewChatThinking(person.id, made.chat.id); // the Thinking control's pick (P10-17)
      // The Research control was on (P8-04): the message is a research question.
      if (sendAsResearch(researchKey(person.id), made.chat.id, text)) {
        navigate(`/chats/${made.chat.id}`);
        return;
      }
      send(made.chat.id, text, adoptNewChatPick(person.id, made.chat.id), files.length > 0 ? () => messageWith(made.chat.id, text, files) : undefined, location);
      navigate(`/chats/${made.chat.id}`);
    } catch (e) {
      setBusy(false);
      setUnsent((u) => ({ text, tries: u.tries + 1 }));
      if (e instanceof ApiError && e.kind === "signed-out") lost();
      else if (e instanceof ApiError && (e.code === "not_built" || e.code === "no_route")) setProblem("This server cannot start a chat yet: that part of it is not built.");
      else setProblem("The chat could not be started. Check that the server is running, then send the message again.");
    }
  }

  return (
    <div className={narrow ? "start is-phone" : "start"}>
      <div className="start-greeting">
        <Arch />
        <h1 className="home-greeting">{narrow ? phoneGreeting(part, person.name) : `Good ${part}, ${person.name}`}</h1>
        {incognito && (
          <p className="start-incognito" role="status">
            Incognito: nothing from this chat is remembered, and it is deleted when you leave it.
          </p>
        )}
      </div>
      {narrow && <InView id="memory"><WaymarksNotice /></InView>}
      {narrow && <InView id="operations"><OperationsNotice /></InView>}
      <div className="composer-column">
        {narrow && !incognito && <InView id="brief"><TodayCard /></InView>}
        {narrow && !incognito && <InView id="money"><MoneyCard /></InView>}
        {narrow && quick}
        <InView id="tasks"><ResearchHint newChatFor={person.id} /></InView>
        <Composer
          key={unsent.tries}
          busy={busy}
          focusKey="start"
          initial={unsent.text}
          fill={fill}
          onSend={begin}
          beside={<InView id="tasks"><ResearchControl newChatFor={person.id} /></InView>}
          settings={<><InView id="connectors"><ConnectorMenu newChatFor={person.id} /></InView><StylePicker newChatFor={person.id} /></>}
          model={<ModelPicker newChatFor={person.id} />}
          chips={<InView id="tasks"><ResearchChip newChatFor={person.id} /></InView>}
        />
        {!narrow && <p className="composer-note">{composerNote(answerer(shown))}</p>}
        {problem && (
          <p className="composer-problem" role="alert">
            {problem}
          </p>
        )}
        {!narrow && quick}
        {!narrow && !incognito && <InView id="brief"><TodayCard /></InView>}
        {!narrow && !incognito && <InView id="money"><MoneyCard /></InView>}
      </div>
      {!narrow && <InView id="memory"><WaymarksNotice /></InView>}
      {!narrow && <InView id="operations"><OperationsNotice /></InView>}
    </div>
  );
}

type Loaded =
  | { state: "loading" }
  | { state: "ready"; messages: Message[]; model: ModelChoice }
  | { state: "missing" }
  | { state: "failed" };

/** What will answer the next message, for the line under the composer (composerNote). */
function answerer(model: ModelChoice | undefined): Answerer | undefined {
  if (!model) return undefined;
  if (model.auto) return { auto: true, label: "" }; // the router picks each message's model (P14-04)
  if (!model.model) return undefined;
  return { auto: false, label: model.model.label || model.model.name, test: model.model.test === true };
}

/** The chat at this address. Each chat gets a screen of its own, so nothing of the last one shows. */
export function ChatPage({ person }: { person: Person }) {
  const { id = "" } = useParams();
  return <OneChat key={id} id={id} name={person.name} />;
}

/** One chat: the conversation on its current branch, and the composer under it. */
function OneChat({ id, name }: { id: string; name: string }) {
  const { chats, put, lost } = useChats();
  const listed = chats.find((c) => c.id === id);
  const chatHeading = listed ? titleOf(listed) : "Chat";
  const live = useLive(id);
  const [loaded, setLoaded] = useState<Loaded>({ state: "loading" });
  const shown = useShownChoice(id, loaded.state === "ready" ? loaded.model : undefined);
  const scroller = useRef<HTMLDivElement>(null);
  const stick = useRef(true);
  const held = useRef(false); // a finger is on the chat
  const narrow = useNarrow(); // a phone: no note under the composer (P10-07)
  // A message taken back before the reply read it is in the box again (P24, steering).
  const [back, setBack] = useState<{ text: string; n: number }>();
  useEffect(() => onTakenBack((chat, text) => chat === id && setBack((b) => ({ text, n: (b?.n ?? 0) + 1 }))), [id]);

  // The phone's composer grows when it takes the focus and shrinks when it
  // leaves (P10-07): the end of the chat stays in view if it was.
  useEffect(() => {
    const el = scroller.current;
    if (!el || typeof ResizeObserver === "undefined") return;
    const watch = new ResizeObserver(() => {
      if (stick.current && !held.current) el.scrollTop = el.scrollHeight;
    });
    watch.observe(el);
    return () => watch.disconnect();
  }, [loaded.state]);

  const load = useCallback(
    async (quiet: boolean) => {
      if (!quiet) setLoaded({ state: "loading" });
      try {
        const opened = await openChat(id);
        put(opened.chat);
        setLoaded({ state: "ready", messages: opened.messages, model: opened.model });
        // The record now holds what an ended turn wrote, so the turn can go.
        const left = leftWaiting(id);
        settle(id);
        // A turn that has not ended, sent before this page was opened or
        // from another window: join its stream.
        const waiting = opened.turns.at(0);
        if (waiting) join(id, waiting.id);
        // A message that came as the turn ended is settled right after it (P24, steering).
        else if (left) window.setTimeout(() => void load(true), 600);
      } catch (e) {
        if (e instanceof ApiError && e.kind === "signed-out") lost();
        else if (quiet) return; // what is on the screen stays
        else setLoaded({ state: e instanceof ApiError && e.kind === "missing" ? "missing" : "failed" });
      }
    },
    [id, put, lost],
  );

  useEffect(() => {
    stick.current = true;
    void load(false);
  }, [load]);

  // When the turn ends, read the chat again: the record is the truth, and
  // it says whether another turn is waiting.
  const ended = live !== undefined && !isActive(live) && !live.settled;
  const ready = loaded.state === "ready";
  useEffect(() => {
    if (ended && ready) void load(true);
  }, [ended, ready, load]);

  const messages = loaded.state === "ready" ? loaded.messages : undefined;
  const items = useMemo(() => (messages ? layout(messages, live) : []), [messages, live]);

  // Follow the reply down the page, unless the person has scrolled up to read.
  useLayoutEffect(() => {
    const el = scroller.current;
    if (el && stick.current && !held.current) el.scrollTop = el.scrollHeight;
  }, [items]);

  function scrolled() {
    const el = scroller.current;
    if (el) stick.current = el.scrollHeight - el.scrollTop - el.clientHeight < 80;
  }

  // While a finger is on the chat the page never moves it: following the
  // reply down then fought the person's own scrolling, and near the end of a
  // chat on a phone the list could not be moved at all (the owner, December
  // 2, 2026). A wheel turned upward lets go of the end at once, for the
  // same reason, without waiting to be 80 pixels away.
  function touched(down: boolean) {
    held.current = down;
    if (!down) scrolled();
  }

  function wheeled(e: { deltaY: number }) {
    if (e.deltaY < 0) stick.current = false;
  }

  function sendHere(text: string, files: File[], location?: SentPosition) {
    stick.current = true;
    if (sendAsResearch(id, id, text)) return; // the Research control was on (P8-04): the message is a research question
    if (isActive(live)) {
      // A reply is being written: the message joins it (P24, steering).
      void steer(id, text, files.map((f) => f.name), files.length > 0 ? () => messageWith(id, text, files) : undefined);
      return;
    }
    send(id, text, takePick(id), files.length > 0 ? () => messageWith(id, text, files) : undefined, location);
  }

  if (loaded.state === "missing" || loaded.state === "failed") {
    return (
      <div className="chat">
        <div className="chat-scroll">
          <div className="chat-state">
            <h1 className="page-title">{loaded.state === "missing" ? "This chat is not here" : "The chat could not be opened"}</h1>
            <p className="quiet">
              {loaded.state === "missing"
                ? "There is no chat at this address in your record. It may have been deleted."
                : "Keystone did not answer. Check that the server is running, then try again."}
            </p>
            {loaded.state === "missing" ? (
              <Link to="/" className="button">
                Start a new chat
              </Link>
            ) : (
              <button type="button" className="button" onClick={() => void load(false)}>
                <Icon name="retry" size={16} />
                Try again
              </button>
            )}
          </div>
        </div>
      </div>
    );
  }

  const busy = isActive(live);
  // A chat on Auto needs no model picked by hand (P14-05: the admin may allow none).
  const noModel = loaded.state === "ready" && !loaded.model.model && shown?.auto !== true;
  const answers = loaded.state === "ready" ? answerer(shown) : undefined;

  return (
    <div className="chat">
      {/* The page's heading, for a screen reader: the header's title is a button that opens the chat's menu. */}
      <h1 className="offscreen">{chatHeading}</h1>
      <FindBar chatId={id} scroller={scroller} items={items} />
      <div className="chat-scroll" ref={scroller} onScroll={scrolled} onTouchStart={() => touched(true)} onTouchEnd={() => touched(false)} onTouchCancel={() => touched(false)} onWheel={wheeled}>
        <IncognitoMark chatId={id} />
        <ArchivedNote chatId={id} />
        <ImportedNote chatId={id} />
        {loaded.state === "loading" ? (
          <div className="chat-state" aria-busy="true">
            <p className="quiet">Opening the chat.</p>
          </div>
        ) : items.length === 0 ? (
          <div className="chat-state">
            <p className="quiet">Nothing has been said in this chat yet.</p>
          </div>
        ) : (
          <Conversation items={items} />
        )}
        <Approvals chatId={id} />
        <InView id="tasks">
          <Tasks chatId={id} onEnded={() => void load(true)} />
          <ResearchCards chatId={id} onEnded={() => void load(true)} />
        </InView>
      </div>
      <div className="composer-dock">
        <div className="composer-column">
          {noModel && (
            <p className="composer-problem" role="alert">
              {(loaded.state === "ready" && loaded.model.reason) || "There is no model to answer in this chat."}
            </p>
          )}
          {narrow && <AttachedChats chatId={id} />}
          <InView id="tasks"><ResearchHint chatId={id} /></InView>
          <Composer
            busy={busy || loaded.state === "loading"}
            joins={busy}
            fill={back}
            stopping={live?.stopping ?? false}
            focusKey={id}
            onSend={sendHere}
            onStop={busy ? () => stop(id) : undefined}
            beside={<><AttachChatRow chatId={id} /><InView id="tasks"><ResearchControl chatId={id} /></InView></>}
            settings={<><InView id="connectors"><ConnectorMenu chatId={id} /></InView><StylePicker chatId={id} /></>}
            model={<ModelPicker chatId={id} initial={loaded.state === "ready" ? loaded.model : undefined} />}
            chips={<><AttachedChats chatId={id} /><InView id="tasks"><ResearchChip chatId={id} /></InView></>}
          />
          {/* A phone has no room for the note: the footnote is at the foot of
              the model's sheet and the model is on its chip. The test
              tenant's notice stays on screen (P10-07). */}
          {!narrow ? <p className="composer-note">{composerNote(answers)}</p> : shown?.model?.test ? <p className="composer-note is-test">Test tenant: recorded test replies</p> : null}
        </div>
      </div>
      <Inspector chatId={id} />
      <InView id="artifacts"><ArtifactPanel chatId={id} /></InView>
      <Outline chatId={id} items={items} name={name} />
    </div>
  );
}
