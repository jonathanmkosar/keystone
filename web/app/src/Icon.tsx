// Line icons, drawn as in the mockups: 24 by 24, stroked in the current
// text colour.

const shapes = {
  sidebar: (
    <>
      <rect x="3" y="4" width="18" height="16" rx="3" />
      <path d="M9 4v16" />
    </>
  ),
  plus: <path d="M12 5v14M5 12h14" />,
  search: (
    <>
      <circle cx="11" cy="11" r="6" />
      <path d="m20 20-4.5-4.5" />
    </>
  ),
  web: (
    <>
      <circle cx="12" cy="12" r="8" />
      <path d="M4 12h16M12 4c-2.5 2.2-3.5 5-3.5 8s1 5.8 3.5 8c2.5-2.2 3.5-5 3.5-8s-1-5.8-3.5-8" />
    </>
  ),
  chats: <path d="M5 5h14v10H9l-4 4z" />,
  projects: <path d="M3 7h7l2 2h9v10H3z" />,
  artifacts: (
    <>
      <rect x="4" y="4" width="10" height="10" rx="2" />
      <path d="M10 20h8a2 2 0 0 0 2-2v-8" />
    </>
  ),
  agents: <path d="M4 18h16M7 14h10M10 10h4" />,
  scheduled: (
    <>
      <circle cx="12" cy="12" r="8" />
      <path d="M12 8v4l3 2" />
    </>
  ),
  chevron: <path d="m6 9 6 6 6-6" />,
  // A light bulb: how hard the model thinks (P10-17).
  thinking: <path d="M9.5 18h5M10.5 21h3M12 3a6 6 0 0 0-3.6 10.8c.7.5 1.1 1.3 1.1 2.1V16h5v-.1c0-.8.4-1.6 1.1-2.1A6 6 0 0 0 12 3z" />,
  sun: (
    <>
      <circle cx="12" cy="12" r="4" />
      <path d="M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6l1.4 1.4M17 17l1.4 1.4M5.6 18.4 7 17M17 7l1.4-1.4" />
    </>
  ),
  moon: <path d="M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5z" />,
  system: (
    <>
      <rect x="3" y="5" width="18" height="12" rx="2" />
      <path d="M9 21h6M12 17v4" />
    </>
  ),
  signout: (
    <>
      <path d="M10 4H6a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h4" />
      <path d="M15 8l4 4-4 4M19 12H9" />
    </>
  ),
  retry: (
    <>
      <path d="M4 12a8 8 0 0 1 14-5.3L20 9" />
      <path d="M20 4v5h-5" />
      <path d="M20 12a8 8 0 0 1-14 5.3L4 15" />
      <path d="M4 20v-5h5" />
    </>
  ),
  settings: (
    <>
      <path d="M4 7h9M17 7h3M4 17h3M11 17h9" />
      <circle cx="15" cy="7" r="2" />
      <circle cx="9" cy="17" r="2" />
    </>
  ),
  // The Settings home's rows (P10-16), and the back arrow of a screen opened from it.
  person: (
    <>
      <circle cx="12" cy="8.5" r="3.5" />
      <path d="M5 20a7 7 0 0 1 14 0" />
    </>
  ),
  shield: <path d="M12 3 5 6v5c0 4.5 3 8 7 10 4-2 7-5.5 7-10V6z" />,
  key: (
    <>
      <circle cx="8" cy="15" r="4" />
      <path d="m11 12 8-8M16 7l2 2M14 9l2 2" />
    </>
  ),
  styles: <path d="M4 19h4M6 19 11 5h2l5 14M8.5 13h7M16 19h4" />,
  approve: (
    <>
      <circle cx="12" cy="12" r="8" />
      <path d="m8.5 12.5 2.5 2.5 4.5-5" />
    </>
  ),
  usage: <path d="M5 20V12M10 20V6M15 20v-9M20 20V9M3 20h18" />,
  back: <path d="m15 6-6 6 6 6" />,
  send:<path d="M12 19V5M6 11l6-6 6 6" />,
  stop: <rect x="7" y="7" width="10" height="10" rx="2" />,
  copy: (
    <>
      <rect x="8" y="8" width="12" height="12" rx="2" />
      <path d="M16 8V5a1 1 0 0 0-1-1H5a1 1 0 0 0-1 1v10a1 1 0 0 0 1 1h3" />
    </>
  ),
  check: <path d="m5 12.5 4.5 4.5L19 7.5" />,
  caret: <path d="m9 6 6 6-6 6" />,
  play: <path d="M8 5v14l11-7z" />,
  repeat: (
    <>
      <path d="M19.5 13a7.5 7.5 0 1 1-2.2-6.3L20 9.4" />
      <path d="M20 4.5v5h-5" />
    </>
  ),
  forward: <path d="M4 6v12l8-6zM12 6v12l8-6z" />,
  star: <path d="m12 4 2.5 5.1 5.5.8-4 3.9.9 5.6-4.9-2.6-4.9 2.6.9-5.6-4-3.9 5.5-.8z" />,
  pencil: (
    <>
      <path d="M4 20h4L19 9l-4-4L4 16z" />
      <path d="m13 7 4 4" />
    </>
  ),
  trash: (
    <>
      <path d="M4 7h16M10 4h4M6 7l1 13h10l1-13" />
      <path d="M10 11v5M14 11v5" />
    </>
  ),
  tool: <path d="M5 19h14M7 15h10M9.5 11h5" />,
  // A connector (P7-04): a plug.
  money: (
    <>
      <path d="M4 7.5A2.5 2.5 0 0 1 6.5 5H17v3" />
      <path d="M4 7.5A2.5 2.5 0 0 0 6.5 10H20v9H6.5A2.5 2.5 0 0 1 4 16.5z" />
      <path d="M16 14.5h.01" />
    </>
  ),
  today: (
    <>
      <path d="M5 6.5h14v13H5zM5 10.5h14M9 4v4M15 4v4" />
      <path d="m9.5 15 2 2 3.5-3.5" />
    </>
  ),
  skills: <path d="M13 3 5 13.5h6L10 21l8-10.5h-6z" />,
  plug: <path d="M9 3v5M15 3v5M6 8h12v3a6 6 0 0 1-12 0zM12 17v4" />,
  // Gmail and Calendar's steps (P12-02).
  mail: (
    <>
      <rect x="3" y="5" width="18" height="14" rx="2" />
      <path d="m4 7 8 6 8-6" />
    </>
  ),
  calendar: (
    <>
      <rect x="4" y="5" width="16" height="15" rx="2" />
      <path d="M4 10h16M9 3v4M15 3v4" />
    </>
  ),
  info: (
    <>
      <circle cx="12" cy="12" r="8.5" />
      <path d="M12 11v5M12 7.8v.4" />
    </>
  ),
  alert: (
    <>
      <path d="M12 4 3 19h18z" />
      <path d="M12 10v4M12 16.5v.5" />
    </>
  ),
  operations: <path d="M4 13h4l2-6 4 12 2-6h4" />, // Operations, as in the sidebar of Operations.html (P11-03)
  // The turn inspector's, as in the chat header of MainDark.html (P5-04).
  layers: (
    <>
      <path d="m12 3 9 5-9 5-9-5z" />
      <path d="m3 13 9 5 9-5" />
    </>
  ),
  pin: (
    <>
      <path d="M9 4h6l-1 6 3 3H7l3-3z" />
      <path d="M12 13v7" />
    </>
  ),
  close: <path d="M6 6l12 12M18 6 6 18" />,
  // An attached chat (P5-06): a chat's bubble with a link.
  chatlink: (
    <>
      <path d="M4 5h12v8H8l-4 4z" />
      <path d="M14 17h2a2.5 2.5 0 0 0 0-5M20 17h-2a2.5 2.5 0 0 1 0-5" />
    </>
  ),
  // A handoff (P5-06): out of one chat and on into the next.
  handoff: (
    <>
      <path d="M4 5h9v6M4 5v9h6" />
      <path d="M13 15h7M17 12l3 3-3 3" />
    </>
  ),
  // The Memory screen's (P6-07): a page with a corner turned down.
  memory: (
    <>
      <path d="M6 3h9l3 3v15H6z" />
      <path d="M9 10h6M9 14h6M9 18h4" />
    </>
  ),
  // An incognito chat's (P6-07): an eye with a line through it.
  incognito: (
    <>
      <path d="M3 12s3.5-6 9-6 9 6 9 6-3.5 6-9 6-9-6-9-6z" />
      <path d="M4 4l16 16" />
    </>
  ),
  // A project's knowledge file (P9-01): a page with a folded corner.
  file: (
    <>
      <path d="M6 3h8l4 4v14H6z" />
      <path d="M14 3v4h4M9 12h6M9 16h6" />
    </>
  ),
  // Settings, Photo size (P9-06): a picture with a hill and a sun.
  photo: (
    <>
      <rect x="3.5" y="5" width="17" height="14" rx="2" />
      <path d="m4 17 5-5 4 4 2.5-2.5L20 18" />
      <circle cx="15.5" cy="9.5" r="1.5" />
    </>
  ),
  // The artifact panel's (P9-03): save a file, a link, and open on its own.
  download: <path d="M12 4v11M7 10l5 5 5-5M5 20h14" />,
  link: <path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1" />,
  open: <path d="M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5" />,
  // Dictation's microphone (P10-01), after New Keystone's.
  mic: <path d="M12 3a3 3 0 0 0-3 3v6a3 3 0 0 0 6 0V6a3 3 0 0 0-3-3zM18 11a6 6 0 0 1-12 0M12 17v4M9 21h6" />,
  // A sound wave: voice mode (P10-02).
  voice: <path d="M4 10v4M8 6v12M12 9v6M16 4v16M20 10v4" />,
  // The phone's ... button in a chat's header (decision 0590): three dots.
  more: <path d="M5 12h.01M12 12h.01M19 12h.01" strokeWidth="3.5" />,
  // The phone's round menu button, which opens the sidebar (P10-07): two lines, the lower one shorter.
  menu: <path d="M4 9h16M4 15h10" />,
  // Location per message (P10-06): a map pin.
  location: (
    <>
      <path d="M12 21s-6-5.6-6-11a6 6 0 0 1 12 0c0 5.4-6 11-6 11z" />
      <circle cx="12" cy="10" r="2.2" />
    </>
  ),
  // The tune while Keystone works (P10-12): a speaker sounding, and one muted.
  speaker: <path d="M4 9.5h3.5L12 6v12l-4.5-3.5H4zM15.5 9.5a3.5 3.5 0 0 1 0 5M18 7a7 7 0 0 1 0 10" />,
  speakerOff: <path d="M4 9.5h3.5L12 6v12l-4.5-3.5H4zM16 10l4 4M20 10l-4 4" />,
  // The chat's menu (P10-15): a new chat, the outline, archive, and a
  // message kept in context, which is not the chat's pin.
  newchat: <path d="M12 5H6a2 2 0 0 0-2 2v11a2 2 0 0 0 2 2h11a2 2 0 0 0 2-2v-6M17.5 3.5l3 3L13 14h-3v-3z" />,
  outline: (
    <>
      <path d="M9 6h11M9 12h11M9 18h11" />
      <path d="M4.5 6h.01M4.5 12h.01M4.5 18h.01" strokeWidth="3" />
    </>
  ),
  archive: (
    <>
      <rect x="3" y="4" width="18" height="5" rx="1.5" />
      <path d="M5 9v9a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V9M10 13h4" />
    </>
  ),
  keep: <path d="M7 4h10v16l-5-3.5L7 20z" />,
  up: <path d="m6 15 6-6 6 6" />,
} as const;

export type IconName = keyof typeof shapes;

export function Icon({ name, size = 20 }: { name: IconName; size?: number }) {
  return (
    <svg className="ico" width={size} height={size} viewBox="0 0 24 24" aria-hidden="true">
      {shapes[name]}
    </svg>
  );
}
