# Side menu, chat menu and Settings, after the owner's screenshots

The owner's ask of November 29, 2026, with eight phone screenshots of a reference chat app (Recents with a filter menu, a chat row's menu, the side menu, a chat's menu, a conversation outline, the side menu with pinned projects, Settings with Appearance tiles and Sign out):

> "For submenu we should pinned and for recent there should limit and then view all and options like they do in the views. Also setting Intial letter for first name is put on bottom with new chat button on side menu and it transparent and is fixed as your scroll down on side menu. Also move to settings layout like this one as will sign out. Review on each part of the views ... name all the added and remove and refactoring is need. I want to parralize and loop so all is done in one go."

The screenshots are reference for layout and behaviour only. Keystone keeps its own mark, words, colours and tokens (`design/README.md`); nothing is copied from the reference app's look, names or icons.

## The gap list, screen by screen

### 1. Side menu (screenshots 4 and 7)

| Today (`web/app/src/Shell.tsx`) | Change |
| --- | --- |
| "New chat" row near the top | **Remove**; New chat moves to the foot |
| Places: Projects, Artifacts, Agents, Scheduled, Memory, Operations | Keep |
| "STARRED" group of chats | **Refactor** into **Pinned**: one collapsible group (a chevron, its open state remembered in the browser) holding pinned chats and pinned projects; a project row has a chevron and opens the project |
| Projects group (`SidebarProjects`) | Keep, below Pinned; a pinned project shows only in Pinned |
| "RECENTS" shows 30 chats, then "All chats" | **Refactor**: shows `interface.sidebar_recents` chats (default 10), then **View all ›**, which opens the Recents screen |
| Rows have no menu | **Add** a row menu (a … on hover or focus, a long press or right-click on a phone): Pin or Unpin, Rename, Share, Add to project, Archive, Delete (Delete confirms) |
| Rows have no kind | **Add** a small icon on each row: a chat, a project chat, a scheduled run, an agent run |
| Foot: initials, full name, settings cog, sign-out button | **Refactor**: a round button with the first letter of the person's first name (opens Settings), and beside it a **New chat** pill. The foot is translucent (backdrop blur over the list) and fixed at the bottom while the menu scrolls beneath it. **Remove** the sign-out button (it moves to Settings) and the name |

### 2. Recents screen (screenshots 1 and 2)

| Today (`/chats`, `ManageChats.tsx`) | Change |
| --- | --- |
| Title "Chats", a table with search, filter chips, sort, select and delete | **Refactor**: title "Recents"; a list of rows (title, then "New · 14 minutes ago" or "Yesterday"), the kind icon, an unread or running dot. A **…** button in the header opens a menu: **Select chats** (the existing select and delete, plus archive), then a view choice **All**, **Pinned**, **Archived** with a check on the current one. Search stays (the magnifier). Sort and the other filter chips stay reachable on a wide screen; on a phone they sit behind the … menu |
| No archived chats | **Add** the Archived view: archived chats only, each with Unarchive and Delete |

### 3. A chat row's menu (screenshot 3)

A long press on a row (phone) or its … (desktop) shows the chat's title and its last reply's opening lines above the menu, then: Pin, Rename, Share, Add to project, Archive, Delete. Same actions as the side menu row; one component serves both.

### 4. A chat's own menu (screenshot 6)

| Today | Change |
| --- | --- |
| Desktop: the title opens Rename, Star, Delete. Phone: … opens a sheet with Share, Hand off, the project, Continued from and in | **Refactor** into one menu on both, opened from the title (desktop) and … (phone): **New chat**, **Pin**, **Find in chat**, **Conversation outline**, **Share**, **Rename**, **Hand off**, **Add to project** (or Move, when it is in one), **Archive**, **Delete** (red, confirms). Continued from and Continued in stay as links |
| No find in a chat | **Add** Find in chat: a bar under the header, matches lit in the messages, up and down, a count, Escape closes |
| No outline | **Add** Conversation outline: a sheet (phone) or side panel (desktop) listing every message, You or Keystone (the mark), its first line, its time; a search box "Words from a message" narrows it; a tap scrolls to that message and lights it briefly |
| "Star" | **Rename** to Pin everywhere on screen (the API keeps `starred`) |
| A message's own Pin (keeps it in every call, P5-02) | **Rename** its label to "Keep in context", so Pin means one thing |

### 5. Settings (screenshot 8)

| Today (`Settings.tsx`) | Change |
| --- | --- |
| A row of tabs, then the screen | **Refactor** to grouped lists: rounded groups of rows, each row an icon, its name, a value or a chevron. Groups: **Account** (Profile, Admin access), **Chats** (Models and keys, Styles, Approvals, Web search), **App** (General, Connectors, Voice and dictation where built, Shared links), **Activity** (Usage, Operations). A row opens its screen with a back arrow. On a wide screen the list is a left column and the screen sits beside it |
| Appearance is a tab, and the theme is also in General | **Refactor**: an **Appearance** group on the Settings home with three tiles, Light, Dark and System, each a small drawing of the app in that theme, the chosen one outlined in copper. **Remove** the Appearance tab and the duplicate in General |
| Sign out is in the side menu foot | **Add** a **Sign out** row in red at the bottom of the Settings home. **Remove** it from the side menu |

## The archive and pin contract (P10-13), shared word for word

P10-13 builds the server side. P10-14 and P10-15 build screens against it at the same time, so every lane adds this file, **byte for byte the same**, as `web/app/src/archiveCalls.ts` (identical additions merge cleanly). No lane changes it; a lane that needs another call writes it in its own file.

```ts
// Archiving chats and pinning projects (P10-13). The side menu (P10-14) and
// the chat's menu (P10-15) use these calls; the file is the same in all
// three items. docs/plan/SPEC-menus-and-settings.md has the contract.

import { call, type Chat } from "./api";

/** True for an archived chat. A server before P10-13 never says so. */
export function isArchived(chat: Chat): boolean {
  return (chat as Chat & { archived?: unknown }).archived === true;
}

/** True for a project pinned to the side menu. */
export function isPinnedProject(project: object): boolean {
  return (project as { pinned?: unknown }).pinned === true;
}

/** Archives a chat, or brings it back. It throws when the server refuses. */
export async function archiveChat(id: string, archived: boolean): Promise<Chat> {
  return (await call("PATCH", `/api/v1/chats/${encodeURIComponent(id)}`, { archived })) as Chat;
}

/** Pins a project to the side menu, or takes it off. */
export async function pinProject(id: string, pinned: boolean): Promise<void> {
  await call("PATCH", `/api/v1/projects/${encodeURIComponent(id)}`, { pinned });
}

/** The archived chats, the one active last first. */
export async function listArchivedChats(): Promise<{ chats: Chat[]; more: boolean }> {
  const data = (await call("GET", "/api/v1/chats?archived=only")) as { chats?: Chat[]; more?: boolean } | undefined;
  return { chats: Array.isArray(data?.chats) ? data.chats : [], more: data?.more === true };
}
```

The server's side:

- A chat gains `archived` (boolean, false by default), returned with every chat. `PATCH /api/v1/chats/{id}` accepts `{"archived": true|false}` beside `title` and `starred`.
- `GET /api/v1/chats` leaves archived chats out; `?archived=only` lists only them, with `more` as today.
- The manage table (`internal/turn/manage.go`, `manageCalls.ts`) leaves archived chats out unless its new filter `archived` is asked, which shows only them. Search finds archived chats only under that filter.
- A new message in an archived chat brings it back (it is unarchived), as a new message moves a chat to the top.
- Archiving keeps the pin; an archived chat is in neither Pinned nor Recents in the side menu.
- A project gains `pinned` (boolean, false), returned in the list and the project; `PATCH /api/v1/projects/{id}` accepts `{"pinned": true|false}`. An archived project cannot be pinned (400 with a sentence); archiving a project unpins it.
- Each change is written in the person's audit log, as starring is.
