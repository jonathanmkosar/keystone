# 0995. Settings is about ten short sections, each with its everyday rows first and the rest folded, with one search across every setting

November 29, 2026 · decided in P10-18

## The question

Settings › General was one page about 15,000 pixels tall with thirty groups, and the home beside it listed a dozen screens of different kinds. The owner approved a redesign from five mockups combining two ideas: a sidebar of sections, each short, with what a person changes shown first and the rest folded; and one search that finds any setting and lets it be changed where it is found. What decides a setting's section and its tier, where do the existing pages go, how do the old addresses behave, and how is it laid out on a computer and a phone?

## The decision

- **Eleven sections in four groups**, as the mockup's sidebar: You (Profile, Appearance), Chats (Chats and styles, Approvals, Models and thinking, Memory and knowledge), Agents (Tools, browser and research; Scheduled tasks; Connectors and web search), Activity (Usage and operations; System and limits). General goes away; its rows move into the sections. The pages of their own stay where they were and are opened from their section (Models and keys from Models and thinking, Styles and Shared links from Chats and styles, Connectors and Web search from Connectors and web search, Usage and Operations from Usage and operations, Admin access from Profile), which is lit while one is open.
- **A setting's section follows from its heading**, which follows from its key's prefix (decision [0562](0562-headings-are-worked-out-from-key-prefixes-by-the-screen.md)): a table maps each heading to a section, and a heading it does not name lands in System and limits. A lane that adds a key under a known prefix needs no change to the screen. The photo-size settings another lane is adding get their own prefixes (`uploads.image_max_edge`, `uploads.image_quality`) mapped to "Photo size" in Models and thinking before they land.
- **A setting's tier is in the registry**, a `tier` field in its lane file, `"everyday"` or left out for advanced, not a list in the screen. The settings are each lane's to describe, the route carries the field, and the registry refuses an everyday setting a person cannot change. Twenty-four are everyday, at most eight in a section: the defaults an owner reaches for (model, style, chat titles, charts, dictation and its language, waiting words and songs, memory and recall, tools, browser use, research, the time zone and scheduled runs, weather, the usage period, the side menu's recents).
- **What the person cannot change goes to System and limits**, under "Set for the whole install", with the fixed rules after it, read-only. Every other section ends with a line pointing there.
- **Advanced starts folded every time a section opens**, with one line on what is inside, and stays open until the section is left. The section is drawn afresh (React `key`) when another opens.
- **One search, in the sidebar**, across names, short lines, descriptions, keys, headings and sections' names, Advanced and the install's included; the results replace the open screen, in the order of the sidebar, with each section's count in the sidebar and the rest faded. `/` reaches it on a computer, only inside Settings and never while a box has the focus.
- **What you changed** is its own screen, `/settings/changed`, listing the person's own settings that differ from their defaults with the default and the value, Reset each, and Reset all after one question. A section's All / Changed switch shows the same within it. The theme is the Appearance tiles and is not listed.
- **Layout by a container query at 700 pixels** of the settings column: with room, a fluid 220 to 260 pixel sidebar beside the section, a plain list that scrolls with the page; with less, the list of sections or one section with a way back, as on a phone. The sidebar is never sticky and never full height.
- **`/settings/general` goes to the section its anchor names** (a key, an old heading, or a section), and to `/settings` without one. `/settings/appearance` is the Appearance section again.

## Why

- A section of six everyday rows and a folded Advanced is scanned in a glance; the thirty headings survive as the groups inside Advanced, so nothing that was findable is lost.
- Keeping the tier with the setting means a lane adding a setting decides its tier in the same line, and a merge carries it; a list in the screen would drift from the registry.
- A sticky, full-height sidebar was what broke on resize before; a sidebar no taller than its list cannot.
- Drawing the results in place of the screen keeps one set of routes and one place for a change to land.

## What it costs

- A person looking for a setting by its old heading finds it by search, or under Advanced; the heading is still the group's name there.
- The sidebar scrolls away on a long section with Advanced open. The section is short with Advanced folded, and the search reaches everything from the top.
- Between 761 and about 960 pixels of window, with the app's side menu open, the column is under 700 pixels and Settings drills down as on a phone.
- The theme is not in What you changed, and `/` does not reach the search outside Settings.
