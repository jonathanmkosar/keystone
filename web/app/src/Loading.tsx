// Loading, in the real frame (the owner's canvas, "Loading, in the real
// frame", December 2026; decision 1010). While the app finds out who is
// signed in, and while the side menu reads the chats, the person sees the
// frame they are about to use with quiet bars where the words will be, not
// a card that says "Loading." in the middle of an empty page.
//
// Every colour is a token, so both themes are drawn from one sheet
// (loading.css). The bars do not move: nothing here asks for attention.

import { useLocation } from "react-router";
import { partOfDay, phonePlaceholder } from "./composerSheet";
import { Icon } from "./Icon";
import { Mark } from "./Mark";
import { useNarrow } from "./PhoneSheet";
import { loadingTitle, loadingView, places } from "./places";
import "./loading.css";

const chatRows = 6; // the bars under "Loading your chats"; their widths are loading.css's
const chips = 4; // the quick buttons' places under the composer
const pageBars = 5;

/** The side menu's recents while the chats are read: a line of words and bars for rows. */
export function ChatsLoading() {
  return (
    <div className="loading-chats" role="status">
      <p className="loading-label">Loading your chats</p>
      {Array.from({ length: chatRows }, (_, i) => (
        <div key={i} className="loading-row" aria-hidden="true">
          <span className="loading-bar" />
        </div>
      ))}
    </div>
  );
}

/** The quick buttons' places, while they are read. */
export function SuggestionsLoading() {
  return (
    <ul className="suggestions loading-chips" aria-hidden="true">
      {Array.from({ length: chips }, (_, i) => (
        <li key={i} className="loading-chip" />
      ))}
    </ul>
  );
}

/** The new chat screen before the person is known: the mark, a bar for the greeting, the composer's box and the quick buttons' places. */
function HomeLoading({ narrow }: { narrow: boolean }) {
  return (
    <div className={narrow ? "start is-phone" : "start"}>
      <div className="start-greeting">
        <Mark size={narrow ? 34 : 40} />
        <span className="loading-greeting" role="img" aria-label="Loading" />
      </div>
      <div className="composer-column">
        {narrow ? (
          // A phone's composer at rest is one pill: +, the words, the microphone and send.
          <div className="composer loading-composer is-phone" aria-hidden="true">
            <span className="loading-round" />
            <span className="loading-placeholder">{phonePlaceholder}</span>
            <span className="loading-round" />
            <span className="loading-round" />
          </div>
        ) : (
          <div className="composer composer-large loading-composer" aria-hidden="true">
            <span className="loading-placeholder">{`How can I help you this ${partOfDay()}?`}</span>
            <div className="composer-row">
              <span className="loading-round" />
              <span className="loading-round" />
            </div>
          </div>
        )}
        <SuggestionsLoading />
      </div>
    </div>
  );
}

/** Any other page before the person is known: bars where its words will be. */
function PageLoading() {
  return (
    <div className="loading-page" role="img" aria-label="Loading">
      {Array.from({ length: pageBars }, (_, i) => (
        <span key={i} className="loading-bar" />
      ))}
    </div>
  );
}

/**
 * The frame while the app finds out who is signed in: the side menu with
 * its places and bars for the chats, the header, and the page to come.
 * Nothing in it can be pressed: there is nobody yet to press it for.
 */
export function LoadingFrame() {
  const { pathname } = useLocation();
  const narrow = useNarrow();
  const home = loadingView(pathname) === "home";
  const main = ["main", narrow ? "is-phone" : "", narrow && (home || pathname.startsWith("/chats/")) ? "is-under" : ""].filter(Boolean).join(" ");
  return (
    <div className="frame loading-frame" aria-busy="true">
      <nav className="sidebar" aria-label="Keystone">
        <div className="sidebar-head">
          <span className="brand">
            <Mark size={30} />
            <span className="wordmark">Keystone</span>
          </span>
        </div>
        <div className="nav-group" aria-hidden="true">
          {places.map((p) => (
            <span key={p.to} className="nav">
              <Icon name={p.icon} />
              {p.label}
            </span>
          ))}
        </div>
        <div className="nav-group nav-grow">
          <ChatsLoading />
        </div>
        <div className="side-foot" aria-hidden="true">
          <span className="loading-initial" />
          <span className="side-new">
            <Icon name="plus" size={18} />
            New chat
          </span>
        </div>
      </nav>
      <main className={main}>
        {narrow ? (
          <header className="float-header" aria-hidden="true">
            <span className="float-button loading-float">
              <Icon name="menu" size={22} />
            </span>
          </header>
        ) : (
          <header className="header">
            <div className="header-left">
              <span className="header-title">{loadingTitle(pathname)}</span>
            </div>
          </header>
        )}
        <div className="content">{home ? <HomeLoading narrow={narrow} /> : <PageLoading />}</div>
      </main>
    </div>
  );
}
