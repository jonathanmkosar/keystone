import { useEffect, useRef, useState, type ReactNode } from "react";
import { useLocation, useMatch } from "react-router";
import { type Person } from "./api";
import { ChatLinks } from "./ChatLinks";
import { ChatMoreButton } from "./ChatMenu"; // P10-15: the chat's menu
import { useNarrow } from "./PhoneSheet";
import { places, titleFor } from "./places"; // shared with the frame drawn while the app loads (Loading.tsx)
import { ChatTitle } from "./ChatTitle";
import { Icon } from "./Icon";
import { inApp } from "./inApp";
import { IncognitoButton, IncognitoPill } from "./Incognito";
import { ChatProjectChip } from "./Projects";
import { SideMenu } from "./SideMenu";
import { UsageButton } from "./UsageRing";
import { InView } from "./ViewGuard"; // P15-04: what a view the person lacks owns is not drawn
import { placesFor } from "./views";
import { useViews } from "./viewsCalls";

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
  const views = useViews(); // P15-04: the menu's places, as the person has them
  const [open, setOpen] = useState(true);
  const [drawer, setDrawer] = useState(false);
  const narrow = useNarrow(); // a phone: the chat's actions are behind one ... button (decision 0590)

  // A narrow screen shows the sidebar as a drawer, and moving to another
  // screen closes it.
  useEffect(() => setDrawer(false), [location.pathname]);

  // While the drawer is open the page behind it is out of reach (inert, on
  // <main> below), Escape closes it, the focus goes into it, and on closing
  // the focus goes back to the button that opened it.
  const side = useRef<HTMLElement>(null);
  const menuButton = useRef<HTMLButtonElement>(null);
  const drawerOpen = drawer && narrow;
  const wasOpen = useRef(false);
  useEffect(() => {
    if (!drawerOpen) {
      if (wasOpen.current) menuButton.current?.focus();
      wasOpen.current = false;
      return;
    }
    wasOpen.current = true;
    side.current?.querySelector<HTMLElement>("a[href], button:not(:disabled)")?.focus();
    const key = (e: KeyboardEvent) => {
      if (e.key === "Escape") setDrawer(false);
    };
    document.addEventListener("keydown", key);
    return () => document.removeEventListener("keydown", key);
  }, [drawerOpen]);

  // Inside the iPhone app, whose own bar and side menu are over the page: neither is drawn twice.
  if (inApp(navigator.userAgent)) {
    return (
      <div className="frame sidebar-closed">
        <main className={narrow ? "main is-phone is-app" : "main"}>
          <div className="content">{children}</div>
        </main>
      </div>
    );
  }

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
      <nav className="sidebar" aria-label="Keystone" ref={side}>
        {/* The side menu (P10-14). The theme is chosen in Settings, not here (the owner, November 27, 2026). */}
        <SideMenu person={person} places={placesFor(places, views)} onClose={toggle} />
      </nav>
      <button type="button" className="scrim" aria-label="Close sidebar" tabIndex={-1} onClick={() => setDrawer(false)} />
      <main className={main} inert={drawerOpen}>
        {narrow ? (
          // A phone (P10-07, decision 0611): no bar, but round controls
          // floating over the page, which scrolls beneath them.
          <header className="float-header">
            <button type="button" className="float-button" aria-label="Open sidebar" title="Open sidebar" aria-expanded={drawer} ref={menuButton} onClick={toggle}>
              <Icon name="menu" size={22} />
            </button>
            <div className="float-centre">
              {openChat ? <ChatTitle id={openChat} phone /> : location.pathname !== "/" && <span className="float-pill float-title">{titleFor(location.pathname)}</span>}
            </div>
            <div className="float-end">
              {openChat && (
                <div className="float-pill float-actions">
                  {/* A turn's working mark is in its reply, not here; the ring is the month's usage (the owner, November 27, 2026). */}
                  <InView id="usage"><UsageButton chatId={openChat} /></InView>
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
            {openChat && <InView id="projects"><ChatProjectChip key={openChat} chatId={openChat} /></InView>}
          </div>
          {openChat && <ChatLinks key={openChat} id={openChat} />}
          {/* The new chat's Incognito switch (the owner's canvas, decision 1012). */}
          {location.pathname === "/" && <IncognitoPill />}
        </header>
        )}
        <div className="content">{children}</div>
      </main>
    </div>
  );
}
