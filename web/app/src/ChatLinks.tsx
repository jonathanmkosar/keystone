// The right of a chat's header on desktop (P5-06): "Continued from" with a
// link to the chat this one was handed off from, a link to the newest chat
// handed off from this one, Share where the mockups draw it (MainDark.html),
// and the … that opens the chat's menu. There is no mockup for the links, so
// they are provisional. docs/architecture/attach-and-handoff.md.
//
// Hand off is a row of the chat's menu (ChatMenu.tsx, P10-15), on desktop
// and on a phone; on a phone the links are rows at the menu's foot.

import { Link } from "react-router";
import { useAttached } from "./attached";
import { ChatMoreButton } from "./ChatMenu";
import { useChats } from "./chats";
import { Icon } from "./Icon";
import { ShareControl } from "./ShareControl";
import "./attach.css";

export function ChatLinks({ id }: { id: string }) {
  const { lost } = useChats();
  const a = useAttached(id, lost);

  const newest = a?.handoffs.at(-1);
  const more = (a?.handoffs.length ?? 0) - 1;
  return (
    <div className="chat-links">
      {a?.parent && (
        <Link to={`/chats/${a.parent.id}`} className="chat-link" title={`This chat continues from ${a.parent.title || "an untitled chat"}`}>
          <Icon name="handoff" size={14} />
          <span className="chat-link-words">Continued from</span>
          <span className="chat-link-title">{a.parent.title || "an untitled chat"}</span>
        </Link>
      )}
      {newest && (
        <Link to={`/chats/${newest.id}`} className="chat-link" title={more > 0 ? `Handed off ${more + 1} times. This is the newest.` : "This chat was handed off to it"}>
          <span className="chat-link-words">Continued in</span>
          <span className="chat-link-title">{newest.title || "a new chat"}</span>
          {more > 0 && <span className="chat-link-more">+{more}</span>}
          <Icon name="caret" size={14} />
        </Link>
      )}
      {a && !a.incognito && <ShareControl chatId={id} />}
      <ChatMoreButton id={id} phone={false} />
    </div>
  );
}
