// What a view that is off looks like (P15-04): a screen of it says so in
// place of the screen, and a part of another screen that calls its routes is
// not drawn. The server refuses the routes themselves (403 view_off).
// docs/architecture/views.md.

import type { ReactNode } from "react";
import { Link, useLocation } from "react-router";
import { offScreen, offWords } from "./views";
import { useHasView, useViews } from "./viewsCalls";

/**
 * Draws a screen, or, when the path is a screen of a view the person does
 * not have, the words for it. Settings has its own inside its frame, so the
 * sections stay beside it: App's passes every path under /settings through.
 */
export function ViewGuard({ children, inSettings = false }: { children: ReactNode; inSettings?: boolean }) {
  const { pathname } = useLocation();
  const off = offScreen(useViews(), pathname);
  if (!off || (!inSettings && pathname.startsWith("/settings"))) return <>{children}</>;
  // Settings keeps the page's one h1 for itself.
  const Title = inSettings ? "h2" : "h1";
  return (
    <div className={inSettings ? "sx-section" : "home"}>
      <Title className="page-title">{offWords.title}</Title>
      <p className="quiet">{offWords.line(off.label)}</p>
      <Link to="/" className="button">
        Back to your chats
      </Link>
    </div>
  );
}

/** Draws its children only when the person has the view. */
export function InView({ id, children }: { id: string; children: ReactNode }) {
  return useHasView(id) ? <>{children}</> : null;
}
