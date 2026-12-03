// The person's list of chats, shared by the sidebar, the header and the
// chats screen, so a new title or a star shows in all three at once. With
// it, since decision 1015, how many of the person's agents are running,
// for the side menu's Agents row: it is read whenever the list is, and at
// no other time.

import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { ApiError, getAgentsSwitch, listChats, type Chat } from "./api";
import { runningCount } from "./sideMenuRules";
import { onEnd, onSignedOut, onTitle, reset } from "./turns";

type Chats = {
  status: "loading" | "ready" | "failed";
  /** Newest message first, as the server lists them. */
  chats: Chat[];
  /** The server has more chats than this list holds. */
  more: boolean;
  /** How many background tasks, scheduled runs and sub-agents were running when the list was last read. */
  running: number;
  /** Reads the list from the server again. */
  refresh: () => void;
  /** Adds a chat, or replaces the one with its id. `front` moves it to the top, as a new message does. */
  put: (chat: Chat, front?: boolean) => void;
  /** Takes a chat out of the list. */
  drop: (id: string) => void;
  /** A call found that the session has ended. */
  lost: () => void;
};

const Context = createContext<Chats | undefined>(undefined);

// How often the count of running agents is read again while it is above
// nothing. The page's own, as the wiki jobs' fold has its own.
const runningRecheckMs = 5000;

export function ChatsProvider({ onSignedOut: lost, children }: { onSignedOut: () => void; children: ReactNode }) {
  const [status, setStatus] = useState<Chats["status"]>("loading");
  const [chats, setChats] = useState<Chat[]>([]);
  const [more, setMore] = useState(false);
  const [running, setRunning] = useState(0);

  const refresh = useCallback(() => {
    listChats().then(
      (list) => {
        setChats(list.chats);
        setMore(list.more);
        setStatus("ready");
      },
      (e) => {
        if (e instanceof ApiError && e.kind === "signed-out") lost();
        else setStatus((s) => (s === "ready" ? s : "failed"));
      },
    );
    // The count on the Agents row, read with the list: no timer asks for it.
    // A count that cannot be read stays as it was; the list's own call says
    // when the session has ended.
    getAgentsSwitch().then(
      (state) => setRunning(runningCount(state)),
      () => {},
    );
  }, [lost]);

  const put = useCallback((chat: Chat, front = false) => {
    setChats((list) => {
      const at = list.findIndex((c) => c.id === chat.id);
      if (at < 0) return [chat, ...list];
      if (front) return [chat, ...list.slice(0, at), ...list.slice(at + 1)];
      const next = list.slice();
      next[at] = chat;
      return next;
    });
  }, []);

  const drop = useCallback((id: string) => setChats((list) => list.filter((c) => c.id !== id)), []);

  useEffect(() => {
    refresh();
    const offTitle = onTitle((id, title) => setChats((list) => list.map((c) => (c.id === id ? { ...c, title } : c))));
    // A turn that ended moved its chat to the top, and may have named it.
    const offEnd = onEnd(() => refresh());
    const offLost = onSignedOut(lost);
    return () => {
      offTitle();
      offEnd();
      offLost();
      // Leaving the signed-in screens: stop following every reply.
      reset();
    };
  }, [refresh, lost]);

  // While something is running, the list and the count are read again, so
  // the Agents row does not go on saying "1 running" after the run ended
  // with no reply on this page to say so. With nothing running, no timer.
  useEffect(() => {
    if (running <= 0) return;
    const timer = window.setInterval(refresh, runningRecheckMs);
    return () => window.clearInterval(timer);
  }, [running, refresh]);

  const value = useMemo(() => ({ status, chats, more, running, refresh, put, drop, lost }), [status, chats, more, running, refresh, put, drop, lost]);
  return <Context.Provider value={value}>{children}</Context.Provider>;
}

export function useChats(): Chats {
  const value = useContext(Context);
  if (!value) throw new Error("useChats is used outside ChatsProvider");
  return value;
}

/** What a chat is called on the screen before it has a title. */
export function titleOf(chat: Chat | undefined): string {
  return chat?.title || "New chat";
}
