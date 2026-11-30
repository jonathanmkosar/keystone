# Screens

Mockups copied from the owner's "Keystone UI" design canvas on November 24, 2026. They are reference markup, not code to ship: styles are inline with exact colour values, and they were written for a canvas viewer, so the `support.js` script tag and the `x-dc` wrapper do nothing in a plain browser. Read them for layout, spacing, components and wording. Build the interface from the tokens in `design/tokens-draft.json`.

Every name, figure and date in them is invented.

| File | Screen | State | Items |
| --- | --- | --- | --- |
| `Theme.html` | The mark, the wordmark, sample controls and every colour, dark and light | Approved | P1-02, P1-03 |
| `MainDark.html` | Chat with an agent at work, dark: tool steps, sub-agents, citations, an approval card, the composer | Approved | P1-04, P4-04, P7-01, P7-02 |
| `MainLight.html` | The same screen, light | Approved | P1-04, P4-04 |
| `Home.html` | New chat: greeting, composer with an attached chat, shortcuts, running now | Approved November 27, 2026; recoloured in copper | P1-04 |
| `Scheduled.html` | Scheduled tasks with run history, one run step by step, and a failed run | Approved November 27, 2026; recoloured in copper | P1-05, P8-03 |
| `Operations.html` | Tiles, needs attention, model health, turns by hour, room to grow | Approved November 27, 2026; recoloured in copper | P1-07, P11-03 |
| `Admin.html` | People, feature switches, this install, the audit log | Approved November 27, 2026; recoloured in copper | P1-07, P11-01 |
| `SettingsMain.html` | Settings on a computer: the sidebar of sections with the search, one short section with its Everyday rows and "Advanced · N settings" folded, the All / Changed switch | Draft; direction approved November 29, 2026 | P10-18 |
| `SettingsSearch.html` | Settings on a computer, searching "photo": matches from every section lit and changeable in place, Advanced ones tagged, a count for each section in the sidebar and the rest faded | Draft; direction approved November 29, 2026 | P10-18 |
| `SettingsPhoneSections.html` | Settings on a phone: the search, "N settings changed" banner and the sections grouped | Draft; direction approved November 29, 2026 | P10-18 |
| `SettingsPhoneSection.html` | Settings on a phone: one section, its Everyday rows, then Advanced folded | Draft; direction approved November 29, 2026 | P10-18 |
| `SettingsPhoneChanged.html` | Settings on a phone: What you changed, old → new with Reset each, and Reset all | Draft; direction approved November 29, 2026 | P10-18 |

The five settings drafts of November 29 were drawn in the light theme's exact colours; the screens are built from the tokens in both themes. Their figures are invented, and some settings they show (a stronger model when a reply falls short, the largest file you can attach) are illustrations rather than settings that exist; the photo sizes arrive with their own lane's item. Their phone list joins Profile and Appearance and leaves out Approvals and System and limits; the screens keep all eleven sections on both (decision 0995).

In the four screens approved on November 27, copper replaced moss as the accent (buttons, switches, the selected tab, the spend bar, the running badge); green stays only for Done and the LOCAL mark, as in `MainLight.html`. Their sidebar draws the light-page mark the owner chose the same day.

## Not designed yet

Sign-in, sub-agents mid-run, background tasks, research mode, projects, uploads, the artifacts panel, the turn inspector, memory, settings' own pages (Models and keys, Styles, Connectors and the like), usage, sharing, and phone layouts. Build these from the tokens and the patterns in the screens above, mark them provisional, and say in the journal where a choice was made without a mockup.
