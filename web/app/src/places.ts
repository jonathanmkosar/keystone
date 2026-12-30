import type { IconName } from "./Icon";

// The side menu's places, and the words the header shows for a path. They
// are here, and not in Shell.tsx, so the frame drawn while the app loads
// (Loading.tsx) shows the same rows and the same title as the frame that
// follows it.

export type Place = { to: string; label: string; icon: IconName };

// Search and Chats are not rows: the magnifier in the sidebar's head opens the
// chats screen with its search box ready (the owner, November 27, 2026).
// Operations is not a row either: it is reached from Settings, under
// Activity (the owner, November 29, 2026: "it's in settings, we don't need
// it"); /operations and the notice's "See Operations" link still open it.
// Agents stays a row though its screen is not built yet: the row carries
// the count of agents that are running (decision 1015).
export const places: Place[] = [
  { to: "/projects", label: "Projects", icon: "projects" },
  { to: "/artifacts", label: "Artifacts", icon: "artifacts" },
  { to: "/agents", label: "Agents", icon: "agents" },
  { to: "/scheduled", label: "Scheduled", icon: "scheduled" },
  { to: "/skills", label: "Skills", icon: "skills" }, // skills and hooks (decision 1098)
  { to: "/brief", label: "Today", icon: "today" }, // P22-09
  { to: "/money", label: "Money", icon: "money" }, // P30
  { to: "/memory", label: "Memory", icon: "memory" },
];

/** The header's words for a path that is not an open chat. */
export function titleFor(path: string): string {
  if (path === "/") return "New chat";
  if (path === "/settings" || path.startsWith("/settings/")) return "Settings";
  if (path.startsWith("/projects/")) return "Projects";
  if (path.startsWith("/memory/")) return "Memory";
  if (path.startsWith("/skills/")) return "Skills";
  if (path.startsWith("/brief/")) return "Today";
  if (path === "/chats") return "Recents";
  if (path === "/operations") return "Operations";
  const place = places.find((p) => p.to === path);
  return place ? place.label : "Keystone";
}

/**
 * What the main area shows while the app is finding out who is signed in:
 * the new chat screen's own shape on the path that opens it, and plain bars
 * anywhere else, where the page to come is not known yet.
 */
export function loadingView(path: string): "home" | "page" {
  return path === "/" ? "home" : "page";
}

/**
 * The header's words while the app loads. An open chat has a title of its
 * own that is not known yet, so it has none: titleFor's "Keystone" would be
 * replaced a moment later.
 */
export function loadingTitle(path: string): string {
  return path.startsWith("/chats/") ? "" : titleFor(path);
}
