import { useEffect, useState, type ReactNode } from "react";
import { useLocation, useMatch } from "react-router";
import { type Person } from "./api";
import { ChatLinks } from "./ChatLinks";
import { ChatMoreButton } from "./ChatMenu"; // P10-15: the chat's menu
import { useNarrow } from "./PhoneSheet";
import { ChatTitle } from "./ChatTitle";
import { Icon, type IconName } from "./Icon";
import { IncognitoButton } from "./Incognito";
import { ChatProjectChip } from "./Projects";
import { SideMenu } from "./SideMenu";
import { UsageButton } from "./UsageRing";

// Search and Chats are not rows: the magnifier in the sidebar's head opens the
// chats screen with its search box ready (the owner, November 27, 2026).
// Operations is not a row either: it is reached from Settings, under
// Activity (the owner, November 29, 2026: "it's in settings, we don't need
// it"); /operations and the notice's "See Operations" link still open it.
const places: { to: string; label: string; icon: IconName }[] = [
  { to: "/projects", label: "Projects", icon: "projects" },
  { to: "/artifacts", label: "Artifacts", icon: "artifacts" },
  { to: "/agents", label: "Agents", icon: "agents" },
  { to: "/scheduled", label: "Scheduled", icon: "scheduled" },
  { to: "/memory", label: "Memory", icon: "memory" },
];

function titleFor(path: string): string {
  if (path === "/") return "New chat";
  if (path === "/settings" || path.startsWith("/settings/")) return "Settings";
  if (path.startsWith("/projects/")) return "Projects";
  if (path === "/chats") return "Recents";
  const place = places.find((p) => p.to === path);
  return place ? place.label : "Keystone";
}

/** The frame every signed-in screen sits in: sidebar, header, main area. */
export function Shell({
  person,
  children,
}: {
  person: Person;
  /** Sign out is in Settings now (P10-16); the prop stays so App.tsx need not change. */
  onSignOut: () => void;
  children: ReactNode;
}) {
  const location = useLocation();
  const openChat = useMatch("/chats/:id")?.params.id;
  const [open, setOpen] = useState(true);
  const [drawer, setDrawer] = useState(false);
  const narrow = useNarrow(); // a phone: the chat's actions are behind one ... button (decision 0590)

  // A narrow screen shows the sidebar as a drawer, and moving to another
  // screen closes it.
  useEffect(() => setDrawer(false), [location.pathname]);

  const frame = ["frame", open ? "" : "sidebar-closed", drawer ? "drawer-open" : ""].filter(Boolean).join(" ");
  // On a phone the header floats over the page (P10-07): a chat and the new
  // chat screen run beneath it, and every other page starts under it.
  const under = openChat !== undefined || location.pathname === "/";
  const main = ["main", narrow ? "is-phone" : "", narrow && under ? "is-under" : ""].filter(Boolean).join(" ");

  function toggle() {
    if (window.matchMedia("(max-width: 760px)").matches) setDrawer((d) => !d);
    else setOpen((o) => !o);
  }

  return (
    <div className={frame}>
      <nav className="sidebar" aria-label="Keystone">
        {/* The side menu (P10-14). The theme is chosen in Settings, not here (the owner, November 27, 2026). */}
        <SideMenu person={person} places={places} onClose={toggle} />
      </nav>
      <button type="button" className="scrim" aria-label="Close sidebar" tabIndex={-1} onClick={() => setDrawer(false)} />
      <main className={main}>
        {narrow ? (
          // A phone (P10-07, decision 0611): no bar, but round controls
          // floating over the page, which scrolls beneath them.
          <header className="float-header">
            <button type="button" className="float-button" aria-label="Open sidebar" title="Open sidebar" onClick={toggle}>
              <Icon name="menu" size={22} />
            </button>
            <div className="float-centre">
              {openChat ? <ChatTitle id={openChat} phone /> : location.pathname !== "/" && <span className="float-pill float-title">{titleFor(location.pathname)}</span>}
            </div>
            <div className="float-end">
              {openChat && (
                <div className="float-pill float-actions">
                  {/* A turn's working mark is in its reply, not here; the ring is the month's usage (the owner, November 27, 2026). */}
                  <UsageButton chatId={openChat} />
                  <ChatMoreButton key={openChat} id={openChat} phone />
                </div>
              )}
              {location.pathname === "/" && <IncognitoButton />}
            </div>
          </header>
        ) : (
        <header className="header">
          <div className="header-left">
            <button
              type="button"
              className="icon-button header-open"
              aria-label="Open sidebar"
              onClick={toggle}
            >
              <Icon name="sidebar" />
            </button>
            {openChat ? <ChatTitle id={openChat} /> : <span className="header-title">{titleFor(location.pathname)}</span>}
            {openChat && <ChatProjectChip key={openChat} chatId={openChat} />}
          </div>
          {openChat && <ChatLinks key={openChat} id={openChat} />}
        </header>
        )}
        <div className="content">{children}</div>
      </main>
    </div>
  );
}
