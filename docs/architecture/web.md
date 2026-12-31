# Web interface

Folder: `web`

The web interface is a React and TypeScript app, built with Vite and compiled into the binary. The source is in `web/app/`. The built files are in `web/dist/`. `web/embed.go` embeds everything in `web/dist/`, and `web.Files()` hands it to the server with `index.html` at its root. `keystone serve` serves it (see [cli.md](cli.md)).

`web/dist/` is committed, so building Keystone needs Go only. Decision [0005](decisions/0005-web-built-files-committed.md) says why. Node is needed only by someone changing the interface.

## Building it

    cd web/app
    npm install
    npm run build

`npm run build` checks the types and then writes `web/dist/`, emptying it first. Commit the source change and the new `web/dist/` together, then run `go run ./tools/rebuild` so the binary carries them. `npm run dev` runs Vite's own server and passes every `/api` call to Keystone on `127.0.0.1:7900`, so the app can be worked on against a running `keystone serve`.

The packages are react, react-dom and react-router, with vite, its React plugin and typescript to build. There is no component kit and no Markdown package (decision [0150](decisions/0150-the-markdown-reader-is-written-here.md)).

## What is there today

The web shell (P4-01), the frame every screen sits in, and the chat screen (P4-04), which has its own section below.

| Part | File | What it does |
| --- | --- | --- |
| Entry | `src/main.tsx` | Mounts the app under the router. |
| Session and routes | `src/App.tsx` | Asks the server who is signed in, then shows one of four states: loading, the server is not ready, sign-in, or the shell with its routes. |
| Server calls | `src/api.ts` | Every call to the Keystone server. See "The API it calls". |
| Sign-in | `src/SignIn.tsx`, `src/signInPage.ts`, `src/signin-page.css` | Lists the people on the install. The person picks their own and types a password. Also the "server is not ready" screen. See "The sign-in page". |
| Sign-in through Cloudflare Access | `src/accessWords.ts`, `src/AccessPage.tsx` | Since P2-06, with no session `App.tsx` asks `POST /api/v1/session/access` once before it shows sign-in. Signed in, the app opens with no card. A verified email that is nobody's, or a disabled person, gets the plain page `AccessPage`, a fifth state with no list of people and no password box. Anything else is sign-in as before. After sign-out the page follows the reply's `leave_to`, a path on its own site, so Cloudflare's session ends too. `accessWords.ts` reads the answers and holds the words, tested by `test/accessWords.test.ts`. See [access.md](access.md). |
| Frame | `src/Shell.tsx` | The sidebar with its starred and recent chats, the header and the main area. |
| Screens | `src/pages.tsx` | The list of every chat, the placeholder for screens later items build, and the page-not-found screen. |
| Chat | `src/Chat.tsx`, `src/Composer.tsx`, `src/Conversation.tsx`, `src/ChatTitle.tsx` | New chat, one chat's conversation, the box a message is written in, and the title with its menu. |
| Chat state | `src/chats.tsx`, `src/turns.ts`, `src/layout.ts` | The list of chats, the replies that are arriving, and the step from messages to what is drawn. |
| Model picker | `src/ModelPicker.tsx`, `src/modelPicks.ts`, `src/model-picker.css` | The menu in the composer that picks the model for a chat, and the picks and held chats it keeps. See "The model picker". The component imports its stylesheet, which is built into `keystone.css` with the others. |
| Reading a reply | `src/Markdown.tsx`, `src/sse.ts` | A model's Markdown as React elements, and the reader for server-sent events. |
| Theme | `src/theme.ts`, `src/ThemeSwitch.tsx`, `public/theme.js` | The choice of dark, light or follow the system. |
| Mark and icons | `src/Mark.tsx`, `src/Icon.tsx` | The mark and the line icons, drawn as in the mockups. |
| Styles | `src/styles.css`, `src/chat.css`, `vite.config.ts` | The frame, the chat screen, and the plugin that turns the design tokens into CSS variables. Both stylesheets are built into `keystone.css`. |

### Routes

Addresses are real paths (decision [0071](decisions/0071-client-side-routes-are-real-paths.md)).

| Path | Screen |
| --- | --- |
| `/` | New chat: the mark, a greeting by time of day and the person's name, and a composer. The first message makes the chat. |
| `/chats` | Recents: every chat as a list, with search, views (All, Pinned, Archived; `?view=pinned` or `?view=archived`), filters, sorting, and select, archive and delete (P4-06, P10-14): see "The Chats screen" and "The side menu and Recents" below. |
| `/chats/<id>` | One chat. |
| `/signin` | Goes to `/` when signed in. Signed out, every path shows sign-in and keeps its address. |
| `/search` | Goes to `/chats` with its search box ready, as the sidebar's magnifier does. |
| `/agents` | The Agents page: background tasks, scheduled runs and sub-agents in every chat ([jobs.md](jobs.md)). |
| `/operations` | Operations and Monitor (P11-03): see its section below. |
| anything else | Page not found, with a link back to the start. |

### The frame

Laid out as in `MainDark.html` and `MainLight.html`. The sidebar is 272 pixels wide. Since P10-14 its contents are the side menu (`SideMenu.tsx`, see "The side menu and Recents" below): the top New chat row, the starred group, the thirty recents and the foot's name and sign-out are gone, and what this paragraph says of the rest still holds. Before that it held the mark and wordmark, a magnifier and a button to close it, New chat, the six places (while Waymarks is the person's knowledge store, the Memory row ends with a small open icon, a quick link to Waymarks' own page: at `knowledge.waymarks_web_address` in a new tab, or else inside Keystone at `/waymarks/` when Keystone runs it (P12-06), or else at `knowledge.waymarks_address`; not a row of its own, at the owner's word that the menu was crowded), the starred chats, the thirty most recent of the others with a link to the rest, and the signed-in person with a sign-out button. The theme switch left the sidebar at the owner's word (November 27, 2026): it is under Settings, General, and on the sign-in screen. Search and Chats are not rows either, also at his word: the magnifier in the sidebar's head opens the Chats screen with the cursor in its search box, and on a phone it is a round button (`.search-button` in `styles.css`). On a phone the drawer's head is the wordmark alone, at 30 pixels, and that round magnifier: no mark and no close button. The drawer takes all but 72 pixels of the screen (at most 360), and the page slides over into that strip with its edge rounded, its menu button still showing; a tap there closes the drawer. The main area has a header with the screen's title, and the content below it. On a chat the title is a button that opens the chat's menu.

Below 760 pixels wide the sidebar becomes a drawer over the page, opened from the header and closed by its own button, by the dimmed area beside it, or by moving to another screen.

### While it loads

Decision [1010](decisions/1010-the-app-loads-inside-its-own-frame.md), from the owner's canvas board "Loading, in the real frame". `Loading.tsx` and `loading.css`.

- **Before the session is known**, `App.tsx` draws `LoadingFrame`: the sidebar with its head, the five places, "Loading your chats" over six bars, a round place for the initial and New chat; the header with the page's title (`loadingTitle`, none for an open chat); and the page. On `/` the page is the new chat screen's shape: the large arch, a bar for the greeting, the composer's pill with the words the real one will say, a bar for the line under it, and four places for the quick buttons. On a phone it is the phone's: the floating menu button, and the quick buttons' places over the composer. On any other path it is five bars (`loadingView`). Nothing in it can be pressed.
- **While the chats are read**, the side menu draws `ChatsLoading` in place of the Recents heading and its rows.
- **While the quick buttons are read**, `Suggestions.tsx` draws `SuggestionsLoading`, so their places are kept.

The bars are still and every colour is a token. The places and the header's titles are in `places.ts`, read by `Shell.tsx` and by `LoadingFrame`, so the two frames show the same rows. The loading frame mirrors the app's home as it is drawn today. Since decision [1011](decisions/1011-the-large-arch-behind-the-greeting-and-the-double-rule-under-the-wordmark.md) that home has the canvas's large arch behind the greeting (`Arch` in `Mark.tsx`, the mark's token colours at 35 percent, as tall as the window has room for up to 350 pixels; on a phone as wide as the screen), and the side menu's head has a 3 pixel double copper rule under the mark and the wordmark, so both are in the loading frame too. Since decision [1012](decisions/1012-the-wide-composer-is-one-pill-with-one-plus-menu.md) the composer is the canvas's pill on a wide screen too. A chat that is opening still says "Opening the chat.", and the other screens keep their own "Loading." lines.

### The sign-in page

Keystone's own sign-in, shown only when Cloudflare is not in front. Decision [1016](decisions/1016-a-models-row-in-plain-words-photo-size-as-two-dropdowns-and-the-sign-in-card.md), from the owner's canvas board "Keystone's own sign-in". `SignIn.tsx`, `signInPage.ts` and `signin-page.css`.

- **The arch and the card.** The large arch (`Arch` in `Mark.tsx`, the one behind the new chat screen's greeting) stands on the card, as wide as the card, 400 pixels at most. `Arch` is not changed: it is wrapped in `.si-arch`, and `.si-arch .start-arch` puts it in the page's flow at full strength in place of `chat.css`'s place and 35 percent. The card has square top corners and the wordmark inside it at 32 pixels, with a 3 pixel double rule under the wordmark in the middle copper (`border-bottom: 3px double var(--c2)`), as under the side menu's wordmark. The board draws the rule along the card's top in the outer copper instead; see decision 1016.
- **The people.** Each is a row of a `radiogroup`: a round avatar in the keystone's colour (`--key`, with the letters in `--page`: dark stone on the light page, ivory on the dark one) holding the person's initials in the serif, the name, and a copper tick on the chosen one. The initials are `initials` in `signInPage.ts`: the first letters of the first and last words, or the first two letters of a one-word name. The page's old function split a name on `/s+/`, the letter s, where `/\s+/` was meant, so "Dana Example" gave "DA"; it now gives "DE".
- **The password.** Its label uses the first name, "Password for Dana" (`passwordLabel`, with `firstName` from `composerSheet.ts`). The box is 48 pixels tall and 16px, so a phone does not zoom in; its focus is a copper border and a soft ring. The button is sunk and grey until a person and a password are there.
- **The theme.** One quiet button under the card in place of the three-way switch inside it. It says the theme that is on ("Theme: Dark", with that theme's icon), and each press wears the next of dark, light and system (`nextTheme`), so every choice is two presses away at most; its longer name for a screen reader, and on hover, also says what a press gives ("Theme: Dark. Press for Light."). The board draws "Dark theme" on a light page, a switch between two; with three choices a button named for the next one could not say which is on.
- **The other states.** The same card says "The server is not ready" and "No one has been added yet", with the arch and the theme button. The setup page, the Cloudflare Access page and the admin's sign-in keep the plain centred card (`.center-card` in `styles.css`) and the three-way switch.

`test/signInPage.test.ts` holds the theme button's order and words, the label, the initials, and that the page and its stylesheet are made as above. Nothing here was seen in a browser when it was built.

### Colours and the theme

Every colour is a CSS variable generated from `design/tokens-draft.json` when the interface is built (decision [0070](decisions/0070-design-tokens-become-css-at-build-time.md)). No colour value is written in the app's stylesheets or components, with two exceptions the tokens have no name for: the dimmed area beside the drawer and the shadow under the composer and the menu are black at part strength. The person's bubble is halfway between the raised ground and the line, mixed in CSS, which is the mockups' value in both themes.

The theme switch offers dark, light and system. Dark leads, as in the design. On Keystone's own sign-in page it is one button that goes through the three (see "The sign-in page"). The choice is kept in the browser under `keystone.theme`. `public/theme.js` applies it before the page paints, so a person who chose light on a dark system sees no dark flash; it is a separate file because the server's content security policy allows no inline script.

### Fonts

Source Serif 4 and IBM Plex Sans are bundled: six variable WOFF2 files for Latin and Latin Extended in `src/fonts/`, about 270 KB, with their rules in `src/fonts.css` and their licence beside them, served by Keystone itself (decision [0301](decisions/0301-the-reading-and-interface-fonts-are-bundled.md)). Fraunces and IBM Plex Mono are named and fall back to system fonts (decision [0072](decisions/0072-fonts-are-named-not-bundled.md)). Replies are 17px with headings in the sans at semibold (decision [0300](decisions/0300-reading-text-for-the-fonts-people-have.md)).

## The chat screen

P4-04, built against the P4-03 contract in [turns.md](turns.md). It is provisional: see "Provisional" below.

### What a person can do

- **Start a chat.** New chat shows the greeting and a composer. Sending makes the chat, sends the message and opens `/chats/<id>`. If the chat cannot be made, the message goes back into the box.
- **Open a chat.** The sidebar and `/chats` list them. The conversation is the chat's current branch.
- **Send and read.** Enter sends, and Shift with Enter makes a new line. The reply arrives as it is written: thinking and tool calls as steps in a card, then the text. While it arrives the send button is a stop button.
- **Stop.** The stop button asks the server to stop the turn. What had arrived is kept, with a line saying the person stopped it.
- **Rename, star, delete.** From the menu under the chat's title. Delete asks once more first.
- **Copy.** A whole reply, or one code block.

### How a reply is drawn

`src/layout.ts` turns messages into items, and `src/Conversation.tsx` draws them.

- A person's message is a bubble on the right. Files and images in it are shown by name.
- The record keeps a tool's results in a message with the role `user`, and a reply that used tools is several assistant messages. On the screen that is one reply: its steps in order, then its text.
- A thinking block is a step that opens to show the thinking. A reply that this page watched arrive says how long the thinking took; one read from the record says only that it thought, because the record does not keep the time. A model that kept its thinking to itself gets a step with nothing to open.
- A tool call is a step with a readable line, that opens to show what was sent and what came back. See "Tool steps" below.
- Text is read as Markdown by `src/Markdown.tsx`: paragraphs, headings, lists, quotes, rules, tables, code blocks with a copy button, and inside a line code, bold, italic, struck text and links. It builds React elements and never sets HTML from text. A link opens in a new tab, and only an `http`, `https` or `mailto` address becomes one. A code block with no closing fence runs to the end, which is what a reply looks like part of the way through.
- **A table in a reply keeps its words whole (interface 035).** A reply's text may break anywhere, so a long address wraps (`.reply-text`, `overflow-wrap: anywhere`). A table sets `overflow-wrap: break-word` for itself (`.md table` in `src/chat.css`): with `anywhere` a browser sizes a column as if a word could be cut between any two letters, and on a phone a column shrank to a few letters. A column is now at least as wide as its longest word, a heading stays on one line (`.md th`, `white-space: nowrap`), and a table wider than the page scrolls sideways inside its `.table-wrap` while the page does not. At 760px and under a cell's side padding is 8px, not 12px. A chart's data table is the same table; its row labels still wrap between words (`src/visuals.css`). Every screen that draws a reply's Markdown draws it through `Markdown.tsx` inside `.md`, so the one rule holds in a chat, a shared chat, research, tasks, a sub-agent's result, a memory page and a Markdown artifact. The test tenant has a recorded turn with two tables to look at: "Show me the berths and the ferries as tables." (`fixtures/test-tenant/turns/tables.json`).
- **An answered approval card leaves the stack (interface 036).** `Approvals` in `src/Approval.tsx` draws only the cards that still wait (`waitingCards` in `src/approvalWords.ts`). The step row of an approved call, in the work box, wears a tag while the turn runs: "approved", "approved for this task" or "always approved" (`answeredTag`, read by `useAnsweredTag`). The sub-agent lane already dropped an answered card. `test/approvalWords.test.ts` holds both as values.
- A stored reply that did not end by the model finishing says so under its text: the person stopped it, it broke off, it reached the length limit, or the model declined.

### Tool steps (P7-01)

Since the tool loop a reply's tools really run, and each step is drawn as it happens ([tool-loop.md](tool-loop.md)):

- **A readable line.** `src/steps.ts` turns a call's name, input and result into a sentence: "Searching your chats for “lighthouse”" while it runs, "Searched your chats for “lighthouse”" with "3 matches" on the right once it has answered, "Read “Planning the lighthouse walk”", "Checked the date and time". A tool with no words of its own reads "Used <name>: " and the first plain values it was sent. Decision [0204](decisions/0204-the-screen-writes-the-steps-line.md).
- **Running.** From its `tool_call` event to its `tool_result`, the row is in the present tense, pulses as thinking does, and says "running" on the right.
- **No result.** A row whose result is an error says what the model asked for, with a tag: "not run" or "stopped" in the plain tag, "failed" or "no such tool" in the error colour.
- **Why it failed (decision 1014, the owner's board "Chat after a failed brief").** A tool that failed outright has a cross in the error colour, what could not be done in ink ("Could not read your calendar") and why on the right in the error colour: "Google needs a new sign-in" or "Harbour notes could not be reached" from the server's `code` and `connector` (the `tool_result` event, a message's `tool_problems`), else "took too long", "broke while it ran" or "could not be recorded" from Keystone's own sentences, else "failed". A lone failed tool heads the closed box with what could not be done. No connector's own words are read for it. `src/stepProblems.ts` writes the words (tested in `test/stepProblems.test.ts`); `src/turns.ts` and `src/layout.ts` carry the problem onto the step.
- **Under a reply whose run failed (decision 1014).** When a tool failed outright or the turn ended in an error, `ReplyRecovery` (`src/ReplyRecovery.tsx`) draws, above the actions, "Reconnect Google" (one for each connector whose sign-in a step found refused, primary, to Settings, Connectors) and "Run again", which sends the person's message before the reply once more with `send` in `turns.ts`; the new reply comes at the end of the chat. Run again is not offered for a message that carried files, since the words alone would leave them out, and is disabled while a turn runs.
- **Collapsed by default.** A row opens to show the tool's name, what it was sent and what came back.
- **The step limit.** The note a turn writes at its step limit (a message with the stop reason `step_limit`) is drawn in a dashed box with the stop mark, as Keystone's words and not the model's.
- A reply's text between steps stays between them, in the order it was written.
- **One closed box (owner's ask, November 28, 2026).** The thinking and the tool calls between two stretches of text are one box, closed until the person opens it. Its one line is what is happening while the reply runs ("Thinking", "Searching the web for …", "… : waiting for you"), with the turning mark when the work is the last thing, and a summary once it is done: "Thought for 4 seconds", the one tool's own line, "Thought for 5 seconds, used 2 tools", "Used 3 tools (1 failed)". `src/workBox.ts` writes the line (tested in `test/workBox.test.ts`), and `Steps` in `src/Conversation.tsx` draws the box. Opened, the steps are listed with each thinking block shown open; a tool row still opens on its own. Artifact cards and sub-agents' lanes are drawn under the box, never inside it, and an approval card is drawn apart as before, so a call waiting for the person is never hidden.
- **One box a reply (owner's ask, December 2, 2026; decision 1005).** A reply has one box, where its first step is, holding every thinking block and tool call of the reply (`gatherWork` in `src/workBox.ts`). A line the model said between two steps is listed among them when it is one paragraph of at most `interface.work_box_said_chars` characters (280); longer text stays under the box. On Auto the open box ends with the model line: since decision 1014, "Answered with <model>, picked by Auto" (the reason on hover) and a "How Auto chose" link, which opens the turn inspector scrolled to How Auto chose the model (`openInspector(chat, turn, "auto")`).
- **The reply's actions are icons only (decision 1014).** Copy, Keep in context, Inspect and Try a stronger model under a reply are 36 pixel icon buttons at every width, each with its name as its label and its hover text (`src/chat.css`). Under a person's message they keep their words on a wide screen.
- **Inside the iPhone app the frame has no header and no side menu (interface 045).** The app's web view ends its user agent with `KeystoneApp` (`inApp`, `src/inApp.ts`), and its own bar and menu are over the page. The word decides nothing else.
- **The page never scrolls, only its lists (decision 1005).** Inside the frame `html` and `body` take no scroll and no overscroll (`src/styles.css`), and the side menu, the content and the chat keep a swipe that reaches their end. The chat follows the newest words of a reply only while no finger is on it (`held` in `src/Chat.tsx`). Both are for the owner's report that the chat locked on his iPhone; neither is proved on a phone from this machine.

It is drawn from the record, so a reload shows the same. Built from the tokens in `src/chat.css`, after the approved step rows of `MainDark.html`. Provisional until the owner approves the agent mockups (P1-05): the running row, the rows with no result, the open body and the step limit's note have no mockup.

### Web search and citations (P7-03)

The web tools' steps and the numbers a reply cites them by ([web-search.md](web-search.md)):

- **Rows.** `web_search` reads "Searching the web for “harbour museum opening hours”" while it runs, then "Searched the web for “…”" with "2 results" (or "1 result", "nothing found") on the right. `web_fetch` reads "Reading museum.example", then "Read “Harbour Museum: opening hours”" with the site on the right, or "Read museum.example" for a page with no title. Both have a globe icon. A search with no key says "Search the web for “…”" with "not set up" in the plain tag, and one in a chat held for sensitive content says "off in this chat"; the open row has the server's sentence.
- **Citations.** `src/citations.tsx` reads a reply's sources out of its web steps' results, in the form the server writes them: blocks of `[n] title` and the address, after the `[Outside content]` paragraph, read until the first block that is not one. The Markdown reader (`src/Markdown.tsx`) has one more pattern, `[n]` not followed by `(`, drawn by `Cite`: a small chip with the number that links to the source in a new tab, with the title and the site on hover and "Source n: title" for a screen reader. A `[n]` that names no source of its reply stays plain text, so a reply that used no web tool reads as it was written. `[1][2]` is two chips. Only an `http` or `https` address becomes a link.
- **Which sources.** Each reply has its own: `Conversation.tsx` wraps a reply in `CitationSources` with the sources of that reply's steps. A number keeps the first source given it. The chips are the same after a reload, because they are drawn from the record.
- **Lists of sources are folded (owner's ask, November 28, 2026).** A list of sources written in a reply or a document, such as the importer's "Sources:" with "- [n] [title](url)" or a research report's "## Sources", is drawn closed, as a small "3 sources" pill that opens to the list. `src/foldSources.ts` finds it: a line saying Sources, References, Citations or Works cited (a heading, bold, or with a colon) followed by list items or bare addresses, outside any code block; the last such list wins, and text after it stays where it was. `Markdown` draws it with `SourcesFold` (`src/SourcesFold.tsx`, `src/sources-fold.css`), so every place that reads Markdown folds it, chats, artifacts and memory pages alike. A research task's card and note fold their sources the same way. Tested in `test/foldSources.test.ts`.

Built from the tokens in `src/citations.css`. There is no mockup for the chip yet, so it is provisional with the agent mockups (P1-05).

### While Keystone works: waiting words and songs (P10-12)

The owner's ask of November 29, 2026: the waiting text rotates, or Keystone sings, Jingle Bells and the like, each word lit as it is sung, with music if wanted. The spec is [SPEC-waiting-words-and-songs.md](../plan/SPEC-waiting-words-and-songs.md).

- **When.** While a reply has no text and either nothing has come or the model is only thinking (`waitsAtFoot`), the turning mark stays at the reply's foot and `WaitSpinner` (`src/WaitLine.tsx`) draws its line; the thinking box keeps its own "Thinking" line without the mark. The first words, a tool call, the end of the thinking or of the turn end it, and the reply is drawn as before. Decision [0950](decisions/0950-the-waiting-line-shows-until-the-first-words-or-a-tool.md).
- **Words or songs.** `interface.wait_style`: `words`, `songs`, or `seasonal` (songs from `interface.wait_season_start` to `interface.wait_season_end`, November 25 to January 6 by default, across New Year; words otherwise). The admin's `interface.wait_songs_allowed` off means words for everyone. Until the settings are read the line says "Thinking", as before.
- **Words** rotate through `interface.wait_words` every `interface.wait_words_seconds`, each fading in.
- **A song** is drawn a line at a time: the word being sung in `--accent`, the sung ones in `--ink`, the rest in `--muted`; a note (♪ or ♫, `--c3`) rises from the mark on each note that falls on the beat; a new line fades in. The songs are data in `src/waitSongs.ts`, one note token per syllable (decision [0951](decisions/0951-songs-are-data-from-the-items-list-checked-by-a-test.md)): Jingle Bells, Deck the Halls, Up on the Housetop, Joy to the World, Jolly Old Saint Nicholas and Silent Night, sung in that order, all public domain in words and tune. Each names, in its `checked` field, the public-domain score its tune was checked against note by note (for the three added on November 29, their earliest printings we could find: 1862, 1867 and 1874); the spec lists them and what each check found, and each is sung as that score prints it (decision [0954](decisions/0954-a-carol-is-sung-as-its-checked-public-domain-score-prints-it.md)). One clock, the time since the wait began at the song's tempo times `interface.wait_tempo`, gives the line, the word and the note (`momentAt` in `src/waiting.ts`), and the tune reads the same clock.
- **The tune** (`src/waitSound.ts`): off until the person turns it on with the speaker button beside the line, which changes their `interface.wait_sound`. A soft bell voice and, for Jingle Bells, a sleigh-bell tick on the beat, all made with the Web Audio API; nothing fetched. The AudioContext is made or resumed only in the composer's send or the speaker's press; it stops when the page is hidden (for the rest of that wait), when the wait ends, and is gentle by default (`interface.wait_volume` 0.5, a master gain of eight tenths of the volume, `voiceGain`). Decisions [0952](decisions/0952-the-tune-is-made-in-the-browser-and-woken-only-by-a-gesture.md) and [0953](decisions/0953-the-speaker-is-the-setting-and-the-songs-place-is-kept-in-the-browser.md).
- **On an iPhone** (decision [0955](decisions/0955-on-an-iphone-the-tune-plays-through-the-silent-switch-and-is-half-as-loud-by-default.md)): the wake starts a one-sample silent buffer inside the gesture, which iOS needs to unlock a page's sound; for someone with the tune on, `navigator.audioSession.type` is set to `"playback"` where the browser has it (Safari 16.4 and later), so the tune plays with the ring switch on silent, and back to `"auto"` when the speaker turns it off (`setPlayback`, `audioSessionType`). A context iOS holds back (`"suspended"`, `"interrupted"`) is asked to resume at each word. The speaker is 44 pixels with a 20-pixel icon on a phone.
- **Never from nothing** (decision [0956](decisions/0956-a-new-word-or-line-never-fades-in-from-nothing.md)): a new word or line fades in from opacity 0.4, so a fade the browser does not advance still leaves the words readable. The reply is drawn again as a new element about 30 milliseconds after the send, when the person's message reaches the record (its key goes from `rsaid` to the message's id), so the first line starts twice; that was left alone.
- **Going on.** When a wait ends the line after the one showing is kept in `localStorage` (`keystone.wait.song`), so the next wait goes on from it; after a song's last line comes the next song. Nothing about a wait goes to the server.
- **Accessibility.** One `role="status"` named "Keystone is working"; the words and lyrics are `aria-hidden` and nothing announces them. The speaker is a toggle button, 44 pixels on a phone. With reduced motion no note rises and nothing fades (`effectsFor`, and `src/wait.css`); the line still changes.
- **Settings** in `settings/interface.json`, under "While Keystone works" on the General screen (`settingsView.ts` maps the `interface.wait_` prefix to that heading); since P10-18 in Chats and styles, with `interface.wait_style` among its everyday rows.
- **Tested** in `test/waiting.test.ts` (the clock, the season, resuming, the settings, the words, when sound may play, reduced motion, when the foot waits, a thinking model's shapes, the tune's gain and the silent switch, and a fade that never starts from nothing) and `test/waitSongs.test.ts` (only the item's public-domain songs, each with its years, its reason and the score its tune was checked against; every syllable has a note; every line ends).
- Shared lines: `Conversation.tsx` (imports, `waits`, `inline`, the foot's spinner), `Composer.tsx` (import, the settings read on open, `wakeWaitSound()` in `send`), `Icon.tsx` (`speaker`, `speakerOff`), `settingsView.ts` (the heading).

Provisional on the owner's look and listen: no mockup draws it, and the tune was heard by no one while it was built; the page was checked to make the AudioContext only on the send, to schedule notes and bell ticks, and to schedule none once hidden. On the owner's iPhone, November 29, 2026, the mark at the foot showed with no line and no speaker and no sound; the follow-up (journal interface 019) reproduced the screen's arrangement with a stand-in thinking stream through the real Chat Completions adapter, but in the browser pane the line and speaker were drawn, so what WebKit did is not proven. A real iPhone and the real model's stream are still to be tried.

### A turn, from send to end

`src/turns.ts` keeps the replies that are arriving, one for each chat, outside the screens (decision [0151](decisions/0151-arriving-replies-live-outside-the-screens.md)). So a reply goes on arriving while the person looks at another chat.

1. `POST /chats/{id}/turns` is sent with the text, and its answer is the stream. The person's message is shown at once, and takes its place in the record when the stream's `message` event brings it.
2. `thinking`, `text` and `tool_call` events build a draft reply, by `index`. A `message` event with the role `assistant` replaces the draft with the stored message. `tool_result` fills in its step.
3. `title` sets the chat's title in the header and the sidebar.
4. `error` is shown under the reply in a red-bordered box. The server's message is used as it is. An error that comes with none gets fixed words by its code.
5. `end` hides the stop button and ends the reading, without waiting for the server to close the stream. The screen then reads the chat again, because the record is the truth, and joins the next turn if one is waiting.

**A dropped stream.** A stream that closes without `end` lost its connection. The page waits a moment and calls `GET /chats/{id}/turns/{turn}/events` with the last id it saw in `Last-Event-ID`, and the reply goes on from the next event. It tries six times, waiting longer each time, and starts counting again whenever an event arrives. After that it says the connection was lost, and that the reply may have gone on without the page.

**Joining a turn.** A chat that is opened while one of its turns has not ended (the page was reloaded, or the message came from another window) reads that turn's events from the first.

**No answer to a send.** If the send gets no answer at all, the page cannot know whether the message arrived. It reads the chat, and joins the turn if there is one.

The stream is read with `fetch`, not `EventSource`: the first stream is the answer to a `POST`, and the page needs to see a refused stream's status and choose when to come back. `src/sse.ts` is the reader, and it was checked against `GET /api/v1/stream/test` with and without `Last-Event-ID`.

### The content security policy

The server sends `default-src 'self'`. The chat screen has no inline script and no `style` attribute in its markup, and loads nothing from another site. One thing sets a style from script: the composer's height, set on the element as the text grows, which the policy allows.

### The model picker

The second pass of P4-04. The button sits in the composer's row just before the send button, as in `MainDark.html` and `MainLight.html`: the model's label and a chevron. The mockups do not draw the menu it opens, so the menu is built from the tokens like the chat's own menu, and opens upwards. On a phone it is as wide as the composer.

**What it lists.** In a chat, the models the chat's model route returns (`GET /chats/{id}/model`, `models`), in its order, each by its label with a mark for its class: `local`, `hosted` or `trusted`. Local and trusted are marked in the "ok" colour, as on the Models and keys screen, because they may read sensitive content. A tick is on the model that will answer. A sentence at the foot says where that model comes from (this chat's last turn, the default setting, the first in the registry, or the test tenant), and a link goes to Models and keys.

**What cannot be picked**, shown greyed with the reason under the label:

- A model whose key is missing: `GET /api/v1/models` says `key_present` is false. Marked "key missing" in the error colour. If the model that will answer is one of these, the button shows a warning mark and says so.
- In a chat that is held to local or trusted models, every hosted model: "Not for this chat: it holds content from a sensitive space, which only a local or trusted model may read." See "A held chat" below.

**Keys.** Arrow keys move between the models that can be picked, Home and End go to the ends, Enter picks, Escape and a click outside close the menu.

**The new chat.** There is no chat yet, so there is no model route. The picker reads `GET /api/v1/models` and the `chats.default_model` value from `GET /api/v1/settings`, and works out the server's choice in the server's own order (`choice` in `internal/turn/model.go`): the default when it names a model a chat can use, or else the first such model by name. A chat can use an entry the registry does not refuse and that is not an embedding model; the server also asks that its adapter is in the build, which all four are today. When the registry holds none, as for the test tenant, there is no picker on the new chat screen and the first message goes as before.

**The test tenant.** Its model route answers with one model, "Recorded turns (test data)", and the source `test`. The picker shows that one entry, ticked, with a sentence that its replies are recorded test data whatever is picked. The server ignores a turn's `model` for it.

**The footnote** under the composer names the model that will answer, as before, and now follows a pick at once: `src/Chat.tsx` reads it from the same store as the picker.

#### How the choice sticks

The server keeps it. A turn that names a `model` and opens it writes that name on the turn's row (`Runner.work` in `internal/turn/runner.go`, as the turn leaves the queue). The chat's next turn that names none, and the chat's model route, take the model of the chat's newest turn that has one (`lastModel` in `internal/turn/store.go`, source `chat`). So the browser keeps nothing for good, and the choice follows the chat to any browser. Decision [0240](decisions/0240-a-pick-goes-with-the-next-message.md).

What the page does, in `src/modelPicks.ts`:

1. A pick is kept for the chat, outside the screens (so it survives opening another chat), and the button and the footnote show it at once. Picking the model the server would use anyway takes the pick back.
2. The next message names it: `POST /chats/{id}/turns` with `{"text", "model"}`. The pick is marked as sent.
3. When that turn ends, the picker reads the model route again and lets the pick go. From then on the server's answer is what it shows. Messages after that name no model.
4. A pick made on the new chat screen moves to the chat its first message makes, and goes with that message.

What the server does with a named model, so what the person sees:

- The model opens, whatever happens after: the chat keeps it. A reply that then fails at the provider (a wrong key, an endpoint that cannot be reached) still leaves the chat on that model, and the failure is shown under the reply.
- The model does not open (`model_unavailable`) or the turn is refused as `sensitive`: no model is written on the turn, the chat stays on the model it had, and the picker goes back to it when it reads the route.
- In a held chat whose fallback chain has a local or trusted model, a hosted pick is left out of the route and the fallback answers. The turn then records the fallback, and the picker shows it after the turn.

#### A held chat

A chat that was sent content from a sensitive space is held to local and trusted models for good ([knowledge-recall.md](knowledge-recall.md), decision [0211](decisions/0211-a-chat-sent-sensitive-content-is-held.md)). **The model route does not say so**: `ModelChoice` has no field for it, `reason` is set only when there is no model at all, and `source` says where the model came from. A held chat still lists its hosted models, and the server refuses a turn on one only when it is sent.

So the page learns it from that refusal. When a turn of the chat fails, the picker reads the turn (`GET /chats/{id}/turns/{turn}`) and, if its error code is `sensitive`, marks the chat as held. A marked chat shows its hosted models as not available, with the reason, and a sentence in the menu. The mark is kept in the browser's local storage under `keystone.chats.held`, a list of chat ids, because a held chat stays held. Decision [0241](decisions/0241-a-held-chat-is-learned-from-a-refused-turn.md).

What it cannot do: mark a chat before a turn has been refused, mark it in another browser, or notice a hosted pick that a local fallback answered without a refusal. The server can close all three by saying in `ModelChoice` that the chat is held: see "What comes next".

**Since P14-04 the server says so**: `ModelChoice.held`, and the picker reads it. The mark in local storage and the read of a refused turn are gone (decision [0696](decisions/0696-only-a-turn-on-auto-sends-a-route-event-and-held-comes-from-the-server.md)); the paragraphs above are how it was. See "Auto (P14-04)" at the end.

#### Its calls

| Call | Function | Used for |
| --- | --- | --- |
| `GET /api/v1/chats/{id}/model` | `chatModel` | The list and the current choice, when a chat opens, when the menu opens, and after each turn ends. |
| `GET /api/v1/models` | `listModels` | Which models have their key stored, and the new chat's list. |
| `GET /api/v1/settings` | `listSettings` | `chats.default_model`, for the new chat. |
| `GET /api/v1/chats/{id}/turns/{turn}` | `getTurn` | Whether a failed turn was refused as `sensitive`. |
| `POST /api/v1/chats/{id}/turns` | `sendMessage` | With `model` when a pick waits to be sent. |

### Not built yet

Edit and retry with the branch switcher, feedback, attachments, the tools menu, the thinking switch, the context meter, share, the turn inspector, citations, sub-agent lanes, search, keyboard shortcuts beyond Enter and Escape, and motion beyond the mark that follows arriving text. A second message cannot be sent while a reply is arriving, though the server would queue it.

### Provisional

- The tokens are a draft, and the chat mockups wait for the owner's approval as a group (P1-04).
- The screen has run against Keystone's own chat routes only briefly, on a build of the P4-03 branch made outside the repo: see the journal, interface 002. Listing, opening, sending, the streamed reply, the title, rename, star and delete ran there. The dropped stream, the reload in the middle of a reply, stop and a failed turn were seen only against a stand-in for the contract, because the test tenant's recorded replies end too soon to interrupt by hand.
- New chat follows `Home.html`, which is a draft in the first round's colours.
- The model picker's button follows the mockups. Its menu, the class marks, the greyed rows with their reasons and every sentence in it have no mockup. It has run against Keystone's own routes with invented models whose endpoints answer nothing, and with the test tenant; never with a model that replies. See the journal, interface 004.

## The settings screens

P11-01. The routes and the screens are described together in [settings-screens.md](settings-screens.md). This section is what they add to the app.

| Part | File | What it does |
| --- | --- | --- |
| Screens | `src/Settings.tsx` | The seven screens under `/settings`, with their tabs: Profile, Appearance, Models and keys, General, and three that say they are not built yet. |
| Styles | `src/settings.css` | Cards, rows, forms, the switch and the pills. Built into `keystone.css` with the other two stylesheets. Every colour is a token. |
| The way in | `src/Shell.tsx` | The person's name at the foot of the sidebar is a link to `/settings`. |
| The theme | `src/App.tsx` | A theme chosen while signed in is also stored as the `appearance.theme` setting, and a stored theme is read at sign-in (decision [0192](decisions/0192-the-theme-is-a-setting-once-chosen.md)). |

`/settings` and every path under it show these screens. A path under it that is no screen goes to `/settings/profile`.

General has no code for any one setting. It draws a control for each setting `GET /api/v1/settings` marks `changeable`, chosen by the setting's type and options (decision [0191](decisions/0191-the-general-screen-is-drawn-from-the-route.md)).

Its calls, all in `src/api.ts`:

| Call | Function | Used for |
| --- | --- | --- |
| `GET /api/v1/settings` | `listSettings` | General (since P10-18 the settings sections, the search and What you changed), and the stored theme at sign-in. |
| `PUT /api/v1/settings/{key}` | `setSetting` | A control on General, and the theme switch. |
| `DELETE /api/v1/settings/{key}` | `resetSetting` | "Reset to default" on General. |
| `GET /api/v1/secrets` | `listSecrets` | The stored key names. |
| `PUT /api/v1/secrets/{name}` | `setSecret` | Storing a key. The answer is not read, and holds no value. |
| `DELETE /api/v1/secrets/{name}` | `deleteSecret` | Removing a key. |
| `GET /api/v1/models` | `listModels` | The models, and the choices the form offers. |
| `POST /api/v1/models` | `addModel` | Adding a model. |
| `PUT /api/v1/models/{name}` | `replaceModel` | Saving an edited model. |
| `DELETE /api/v1/models/{name}` | `removeModel` | Removing a model. |
| `GET /api/v1/profile` | `readProfile` | The profile's text and its limit. |
| `PUT /api/v1/profile` | `writeProfile` | Saving the profile. |

A refusal with a 4xx status other than 404 carries the server's words, and the screen shows them as a sentence. A 401 on any of these calls shows sign-in.

The screens are provisional: there is no settings mockup, and three open owner questions shape them. [settings-screens.md](settings-screens.md) lists what rests on each. Two parts have a board now, the owner's canvas "Settings: models and photo size in words", and are built to it (decision [1016](decisions/1016-a-models-row-in-plain-words-photo-size-as-two-dropdowns-and-the-sign-in-card.md)):

### A model's row in plain words

Models and keys, `ModelRow` in `Settings.tsx`, with the words in `src/modelWords.ts` and the tests in `test/modelWords.test.ts`.

- **The row** shows the model's label (the plain name the person gave it, "Qwen on the Mac mini"), a small tag for where it runs, and two sentences: where it runs, then what it costs. Edit and Remove stay on the row. In a narrow column the buttons go under the words.
- **The tag** (`whereTag`) is `Local` in the "ok" green for a local model, `Cloud` for a hosted one and `Cloud, trusted` for a trusted one, both grey; the stylesheet sets it in capitals. Only a model at home wears the green. The board tags the local model alone; the app tags every model, so a row never leaves where it runs to be guessed.
- **The sentence** (`whereSentence`) is true for the model's class as `internal/models` defines it, and only a local model is said to keep what it is sent at home:

  | Class | What the registry means by it | The sentence |
  | --- | --- | --- |
  | `local` | This machine or the home network. The registry refuses a local entry whose endpoint is anywhere else. | "Runs at home. Nothing you send it leaves the house." For the adapter that runs inside Keystone: "Runs inside Keystone itself. Nothing you send it leaves the house." |
  | `hosted` | Run by someone else. Never sent content from a sensitive space (fixed rule 3). | "Someone else runs it. What you send it leaves the house, and nothing from a sensitive space is ever sent to it." |
  | `trusted` | Not local, and trusted with content from a sensitive space. | "Someone else runs it, and it is marked trusted. What you send it leaves the house, content from sensitive spaces included." |

  A class the registry does not have, which it would refuse, is said to leave the house. The board's two lines for the hosted models ("Quick, for everyday questions.") describe what a model is good for, which the registry does not hold, so the app says where the model runs instead. The test reads the three classes and their meaning from `internal/models/models.go`, so a fourth class, or a changed meaning, fails it.
- **The price sentence** (`priceSentence`) is the registry's price in dollars for a million tokens: "Costs about $3 for a million tokens in, $15 for a million out.", or "No cost is counted for it." for a model with no price, as a local one usually is.
- **A key that is not stored** is said on the row in the error colour (`keyWarning`), because a model that cannot answer should not look ready with Details closed.
- **Details**, closed when the screen opens, is a button with `aria-expanded` that opens the registry's own facts under the row (`modelDetails`): "Name in setup files" (the registry name), the adapter, the provider's model, the address it calls (the endpoint), the context size in tokens, the longest reply (the output limit), the whole price with the cache prices when there are any, the thinking levels a person may pick for it (the route's `thinking_levels`: the entry's own or its adapter's default, by their plain names), and the key's name with whether it is stored.

The class sentences inside the form (`classNotes`) are as they were.

### Photo size as two dropdowns

`PhotoSettings.tsx`, `photoSize.ts` and `photo-size.css`, at `/settings/photos`. One card with two rows for the longest side and a third for the quality. The quality row, "Quality of a shrunken photo" (`uploads.image_quality`), is a dropdown of Low 60, Medium 75, High 85 (the default) and Highest 95 (`qualityChoices`, `qualityLabel`), with a line under it (`qualityLine`) that says higher keeps more detail in more bytes and the tokens stay the same; a value typed on General that is none of the four is shown as the person's own. The board draws only the two size rows; the brief for decision 1016 asked for one dropdown for the size and one for the quality, so both are here. All three rows are one `ChoiceRow`. The two size rows, "For the model at home" (`uploads.image_max_edge_local`) and "For cloud models" (`uploads.image_max_edge_hosted`), each a real `select` that reads like "Medium, 1,024 px" (`optionLabel`), which a phone opens as its own wheel and a keyboard's arrows move through. Before decision 1016 it was two groups of five radio rows. The keys and the values kept are the same, and a choice is still kept as soon as it is made. Under each dropdown a quiet line (`costLine`) says about how many tokens a full phone photo costs at the chosen size, and names the default when another size is chosen; a size typed elsewhere that is none of the five is shown in the dropdown as the person's own, with where it came from. A size the admin holds for the whole install is shown and cannot be changed. On a phone the dropdown is under its name, as wide as the card. [uploads.md](uploads.md) has the rest.

## Approvals (P7-02)

The approval card and the Approvals settings screen. The server's side, the rule and the routes are in [approvals.md](approvals.md). Provisional until the owner approves the agent mockups (P1-05).

| Part | File | What it does |
| --- | --- | --- |
| The card | `src/Approval.tsx`, `src/approval.css` | Keeps the `approval` events of every stream the page reads, by chat, outside the screens, and draws a card under the conversation for each call that waits: the title, why it asks, the server's summary, what it will be sent (opened on request), and **Approve** and **Not now**. Once answered, a line says what was answered. A chat's cards are forgotten when its turn ends. From the approved card in `MainDark.html` and `MainLight.html`, built from the tokens. |
| The waiting step | `src/Conversation.tsx` | The step row of a call that waits says what the model asked for, with "waiting for you", and does not pulse. |
| Step words | `src/steps.ts` | `toolTitle` for the card's title, and "declined" for a call the person declined. |
| The policy list | `src/ApprovalSettings.tsx` | `/settings/approvals`: every tool, whether it only reads and whether its result is Keystone's own, a select of always, ask and never, and "Reset to default". It replaces the placeholder. |
| The way in | `src/Chat.tsx`, `src/api.ts`, `src/Settings.tsx` | One line in `Chat.tsx` draws the cards. One line in `api.ts`'s stream reader passes `approval` events to `onApproval`, and the calls are added at the end of the file. One route in `Settings.tsx`. |

Its calls, all in `src/api.ts`:

| Call | Function | Used for |
| --- | --- | --- |
| `POST /api/v1/chats/{id}/turns/{turn}/approvals/{approval}/approve` | `answerApproval` | Approve on a card. |
| `POST /api/v1/chats/{id}/turns/{turn}/approvals/{approval}/decline` | `answerApproval` | Not now on a card. |
| `GET /api/v1/tools` | `listToolPolicies` | The Approvals screen. |
| `PUT /api/v1/tools/{name}/policy` | `setToolPolicy` | A policy chosen on that screen. |
| `DELETE /api/v1/tools/{name}/policy` | `resetToolPolicy` | "Reset to default". |

A reload in the middle of a wait joins the turn's stream from its first event, so the card comes back. A 409 on an answer says the call was already answered or its reply has ended. The screens have no inline script and no `style` attribute.

Seen in a browser on November 25, 2026, against a server built from this branch on port 7931 with a harness that registered test tools: the card asking after outside content, the input opened, Approve, a card that came back after a reload, Not now leaving the row "declined", and the policy list setting a tool to always. In light and dark, and at phone width.

## Connectors (P7-04)

Settings → Connectors and the tools menu in the composer. The server's side, the rules and the routes are in [connectors.md](connectors.md). There is no mockup for either: provisional with the agent mockups (P1-05).

| Part | File | What it does |
| --- | --- | --- |
| The screen | `src/ConnectorSettings.tsx`, `src/connectors.css` | `/settings/connectors`: each connector with its label, address or command, pills for its kind, its token and its outside mark, the tools it listed (each "reads" or "changes") or why it could not be reached, a switch, "Results are outside content", **Check now**, **Store a token** or **Replace the token**, and **Remove**, which asks once more. A form adds a remote connector: it is added unchecked, its token is stored as `connector.<name>`, and then it is reached, so a refused connector leaves no token behind. A section says how a program on this machine is added, from the command line. It replaces the placeholder. |
| The tools menu | `src/ConnectorMenu.tsx`, `src/connectors.css` | A plug and the number of connectors on, before the model picker. Its menu has a small switch for each connector in this chat, with its number of tools, "Off in Settings" or "Could not be reached", and a link to Settings → Connectors. On the new chat screen the switches are kept in the page, by person, and `applyNewChatConnectors` sends them for the chat the first message makes before the message is sent. A person with no connectors sees no button. It shares the model picker's menu classes. |
| Step words | `src/steps.ts`, `src/Icon.tsx` | "Loaded notes_search, notes_add" with "2 tools" for `load_tools`, and a plug icon. A connector's own tools read "Used notes_search: query “harbour”", as any tool this file does not know. |
| The way in | `src/Chat.tsx`, `src/api.ts`, `src/Settings.tsx` | In `Chat.tsx`: the import, the menu beside each of the two model pickers, and one line in `begin` that applies the new chat's switches. In `api.ts`: the calls, after the tool policies. In `Settings.tsx`: the import and the route. |

Its calls, all in `src/api.ts`:

| Call | Function | Used for |
| --- | --- | --- |
| `GET /api/v1/connectors` | `listConnectors` | The screen, and the new chat's menu. |
| `POST /api/v1/connectors` | `addConnector` | The add form, with `check: false`. |
| `PUT /api/v1/connectors/{name}` | `changeConnector` | The switch, the outside mark, and a token's name after one is stored. |
| `DELETE /api/v1/connectors/{name}` | `removeConnector` | Remove. |
| `POST /api/v1/connectors/{name}/check` | `checkConnector` | Check now, and after the add form. |
| `PUT /api/v1/secrets/{name}` | `setSecret` | A token. It is sent once and leaves the page whether or not it was stored. |
| `GET /api/v1/chats/{id}/connectors` | `chatConnectors` | A chat's menu. |
| `PUT /api/v1/chats/{id}/connectors/{name}` | `switchChatConnector` | A switch in a chat's menu, and the new chat's switches. |

Seen in a browser on November 25, 2026: see "Checked by" in [connectors.md](connectors.md).

## Connect Google (P12-02)

The Google section at the top of Settings → Connectors (`GoogleSettings.tsx`), and the page Google sends the browser back to, `/settings/connectors/google`, which is the same screen: it posts the code and state once, replaces the address with `/settings/connectors` so the code leaves the bar and the history, and reloads the list. The server's side is [google.md](google.md). `ConnectorSettings.tsx` draws a Google connector as "Google", "signed in", with no token field. `ApprovalSettings.tsx` marks a tool with `reaches_others`. The approval card shows each line of its summary on its own line (`approval.css`). `steps.ts` has words for the nine Gmail and Calendar tools, with a mail and a calendar icon.

| Call | Function | Where |
| --- | --- | --- |
| `GET /api/v1/google` | `googleStatus` | The Google section. |
| `POST /api/v1/google/start` | `startGoogle` | Connect Google, Connect again: the browser then goes to the answer's `url`. |
| `POST /api/v1/google/finish` | `finishGoogle` | The return page. |
| `DELETE /api/v1/google` | `disconnectGoogle` | Disconnect, after asking once more. |

Seen in a browser on November 25, 2026: see "Checked by" in [google.md](google.md).

## The turn inspector and pins (P5-04)

The panel that shows what went into a turn, and Pin beside Copy on every message. The server's side and the panel's contents are in [inspector.md](inspector.md). Provisional until the inspector mockup (P1-06): there is none, so it is built from the tokens and the patterns of the chat screen (decision [0273](decisions/0273-the-inspector-is-a-panel-opened-from-a-reply.md)).

| Part | File | What it does |
| --- | --- | --- |
| The panel | `src/Inspector.tsx`, `src/inspector.css` | Keeps which turn is open, outside the screens, and draws the panel on the right: the turn's totals, what the next message leaves out, each call's parts with their tokens, the summary read only, usage, and what recall found. Leave out next turn, Put back and Unpin. Closes with Escape. |
| The actions | `src/MessageActions.tsx` | Pin and Inspect beside Copy on a reply, Copy and Pin under a person's message. |
| Pins | `src/pins.ts` | A chat's pinned messages, by chat, outside the screens, read the first time a screen asks. |
| The way in | `src/Conversation.tsx`, `src/layout.ts`, `src/Chat.tsx`, `src/Icon.tsx`, `src/api.ts` | A reply item carries its turn and the message a pin goes on, and a person's item its id; the actions are drawn beside Copy; one line in `Chat.tsx` draws the panel; three icons (layers, pin, close); the calls at the end of `api.ts`. |

Its calls, all in `src/api.ts`:

| Call | Function | Used for |
| --- | --- | --- |
| `GET /api/v1/chats/{id}/turns/{turn}/inspect` | `inspectTurn` | Opening the panel, and reading it again when a turn of the chat ends. |
| `GET /api/v1/chats/{id}/pins` | `listPins` | A chat's pins, the first time its screen shows a message. |
| `PUT` and `DELETE /api/v1/chats/{id}/pins/{message}` | `setPin` | Pin, and Unpin in the panel. |
| `PUT` and `DELETE /api/v1/chats/{id}/skips/{kind}/{ref}` | `setSkip` | Leave out next turn, and Put back. |
| `GET /api/v1/chats/{id}/skips` | `listSkips` | Not called yet: the inspect route returns the skips. |

The bar that shows how full a call was is a `progress` element, so no style is set from script. Seen in a browser on November 25, 2026: see "Checked by" in [inspector.md](inspector.md).

## Background tasks (P8-01)

A card for each background task under way in the chat, and the note a task writes when it ends. The server's side is [jobs.md](jobs.md). There is no mockup for either: they are built from the tokens and follow the approval card's shape, a first draft until the agent mockups (P1-05).

| Part | File | What it does |
| --- | --- | --- |
| The card | `src/Tasks.tsx`, `src/tasks.css` | Lists the chat's tasks when it opens and whenever one of its turns ends (a turn may have started one with the tool), and draws a card under the conversation for each task under way: "Background task" with its title, where it is ("Using search_chats · 1 step done", pulsing while it works), "Waiting for your approval, in its chat" when a call waits, a link to its own chat ("Open its chat to watch its steps", or "to answer it"), and **Stop**. In the task's own chat the card says so and links back to the chat it was started from. Each card follows its task's stream and comes back after a dropped connection; when the task ends the chat is read again and the card goes. |
| The note | `src/Tasks.tsx` (`TaskNote`), `src/layout.ts`, `src/Conversation.tsx` | A message with the stop reason `task` is drawn as a reply of its own, not joined to the reply before it: "From a background task", a link to the task's own chat, the text, and Copy. `layout.ts` has one more branch, and `Conversation.tsx` one more kind of part. |
| Step words | `src/steps.ts` | `start_background_task` reads "Starting a background task, “title”", and its approval card "Start a background task, “title”". |
| The way in | `src/Chat.tsx`, `src/api.ts` | One line in `Chat.tsx` draws the cards. The calls are added at the end of `api.ts`. |

Its calls, all in `src/api.ts`:

| Call | Function | Used for |
| --- | --- | --- |
| `GET /api/v1/chats/{id}/tasks` | `listTasks` | The cards, and the note's link. |
| `GET /api/v1/chats/{id}/tasks/{task}/events` | `followTask` | Following a task under way, with `Last-Event-ID` after a dropped stream. |
| `POST /api/v1/chats/{id}/tasks/{task}/stop` | `stopTask` | Stop on a card. |
| `POST /api/v1/chats/{id}/tasks` | `startTask` | Not called by a screen yet: a task is started by asking for one, and the model's `start_background_task` asks first. |

Seen in a browser on November 25, 2026, against the server built from this branch on port 7971 with a data folder inside the worktree, as the test tenant: "Find out in the background when the lighthouse walk should start." drew the approval card for the start; once approved, the task ran in its own chat and its note came into the chat as a reply of its own, with the work chat in the sidebar. With a launcher (not kept) that registered a slow stand-in tool and a changing one: a running card and a waiting card side by side; the work chat with its running step and its card; Stop from the work chat, and the stopped note; and **the server killed while one task's tool ran and another waited for an approval, then started again: the page came back to the streams, the first task resumed and its result appeared in the chat, and the second still waited, and finished once approved in its chat.** In light and dark, and at phone width. The only console errors were the refused connections while the server was down.

## Scheduled tasks (P8-03)

`/scheduled`, `src/Scheduled.tsx` with `src/ScheduleForm.tsx`, `src/schedules.ts` and `src/scheduled.css`. Since December 3, 2026 it is drawn to the owner's canvas boards Scheduled and ScheduledStates (decision [1013](decisions/1013-the-scheduled-screen-is-drawn-to-the-canvas.md)); before that it followed the draft `design/screens/Scheduled.html`. The canvas draws the light theme only, and every colour is a token, so the dark theme follows.

- **The header** has a 3 pixel double copper rule under it, **Pause scheduled runs** (**Resume scheduled runs** while they are held) and **New scheduled task**. Under it are the bar that pauses every agent and the zone the times are in, with a link to Settings and what is wrong with the setting when it names no zone. The canvas draws neither; the app needs both.
- **Pausing** shows a toast in the stone colour, "Scheduled runs are paused. Nothing is lost.", with **Undo**, which resumes them. The toast stays for `interface.scheduled_pause_toast` (a time, 8s, each person's own, under Scheduled tasks in Settings) and then a quiet line takes its place for as long as the pause lasts: what a pause does, and **Resume scheduled runs**. A pause made earlier, or with the setting at 0, shows the line at once and no toast. Turning one task off with its switch shows the same toast with its name, "Morning brief is paused. Nothing is lost.", and its **Undo** turns that task on again (`pausedOne`). The canvas draws only the toast for every run; the one for a single task is the app's.
- **The list of schedules**, which the canvas does not draw and the app keeps: each with its recurrence in words, its last run as a pill ("Done today", "Done, late today", "Failed Friday", "Running", "Waiting for you") and its next due time.
- **The chosen schedule** (`?s=` in the address, so a reload keeps it) has the iPhone app's cards since December 27, 2026 (decision [1101](decisions/1101-the-scheduled-screen-has-the-iphone-apps-cards.md)). Its head is the name, Edit, Delete with a confirmation, and Run now.
- **The failed card**, under the head, only while the latest run failed: "Today's run failed." and the run's own reason; Run now is in the head. It reads "Google needs you to sign in again." and offers **Reconnect Google** only when two things hold: the server says Google's sign-in is gone, and the run gave no reason of its own or its reason names Google. The server's word is the one the new chat screen's quick buttons use, `GET /api/v1/suggestions` with a `needs_you` button labelled "Reconnect Google" (`googleReconnect` in `schedules.ts`), and the card's button goes where that one goes, Settings, Connectors. The screen asks only once the latest run has failed. With suggestions switched off the server says nothing, and the strip says the run's own reason.
- **Banners at the top**, under the zone, one for each other task whose latest run failed: the task's name and the strip's words, "Harbour notes: today's run failed. The budget for this run ran out.", with **Reconnect Google** on the same rule, **Run again**, which is that task's Run now, and **Show it**, which chooses it (`failedBanners`). The chosen task has no banner, since its strip says the same under its head. The canvas draws the strip only; the banners are the app's, so a failure is seen whichever task is chosen.
- **Instructions**, cut after a few lines with Show more when they are long.
- **Details**: Active (the switch), Next run, Repeats and Permission, which leads to the approvals. Model, Budget and Incognito are rows only when the task has its own.
- **History**: five runs and then View all, each with its day, how it went, when, how long it took, what it cost and why it was late or failed. A run opens its chat.
- **The form** has the same cards: Name, Instructions, Model and Permission, a Schedule card that says in words what is chosen, and More options. Create or Save waits for a name, instructions and, for a task being changed, a change. At phone width the form is all there is while it is open.

Times are drawn from the text the server sent, which carries the person's zone's offset, never in the browser's zone. The page says them on the browser's own 12 or 24 hour clock (`clocked`); the rules under it write the 24-hour one with no leading zero: "today 7:00", "Tuesday 7:00" within six days either way, "Tuesday 1 Dec 7:00" past that, with the year when it is not this year's. The server's words for a recurrence lose the leading zero on the page (`plainTimes`). The form makes and changes a schedule. While a run is under way the screen reads again every two seconds; otherwise when the soonest due time comes, and every 30 seconds. In a run's own chat the task card says the chat is the task's own and its last reply will be its result, and a note there has no link to itself (`src/Tasks.tsx`). `test/schedules.test.ts` proves the times, the strip, the Google rule, the banners, how often in words, the next run, a run's line, the toasts' words and time and what each Undo does, and that the styles name no colour.

| Call | Function | Used for |
| --- | --- | --- |
| `GET /api/v1/schedules` | `listSchedules` | The list, the switch and the zone. |
| `GET /api/v1/schedules/{id}` | `getSchedule` | The chosen schedule and its runs. |
| `POST /api/v1/schedules`, `PUT /api/v1/schedules/{id}` | `createSchedule`, `updateSchedule` | The form. |
| `DELETE /api/v1/schedules/{id}` | `deleteSchedule` | Delete, once confirmed. |
| `POST /api/v1/schedules/{id}/pause`, `…/resume` | `setScheduleEnabled` | The switch. |
| `POST /api/v1/schedules/{id}/run` | `runScheduleNow` | Run now. |
| `POST /api/v1/schedules/pause-all`, `…/resume-all` | `holdSchedules` | Pause scheduled runs, Resume scheduled runs and Undo. |
| `GET /api/v1/suggestions` | `loadSuggestions` | Whether Google's sign-in is gone, asked once the latest run has failed. |
| `GET /api/v1/settings` | `listSettings` | The budget for scheduled runs, what a schedule with no model runs on, and how long the toast stays. |

Seen in a browser on November 25, 2026, against the server built from this branch on port 7991 with a data folder inside the worktree (removed afterwards), as the test tenant: a daily schedule made for two minutes ahead ran at its time, and its run was a chat in the sidebar titled "Harbour brief, Wed 25 Nov 2026" with the prompt, its step and the reply; a weekdays schedule made for a minute ahead, the server stopped before its time and started again more than two hours later: **one run, "Done, late", "Missed at 14:39 because Keystone was not running. Ran once when it was back."**, and the other schedule, whose time had already run, ran nothing more; Pause all and the held banner, Resume all; Edit to Mondays and Thursdays; Run now, in a chat of its own. In light and dark, and at phone width, where a table that ran wider than the screen was fixed. No console errors.

The redraw of December 3, 2026 (interface 029) has not been seen in a browser: it was built with no browser to hand, and is proved by the tests and the build only.

## The switch that pauses every agent, and budgets (P8-05)

`src/AgentsSwitch.tsx` with `src/agents-switch.css`: one bar with the switch that pauses every agent and schedule, drawn under the Scheduled screen's header and above the task cards in a chat. Running, it says background tasks and scheduled runs go on by themselves, with **Pause all agents**; paused, it says they wait where they stopped and no schedule starts a run, how many are still stopping, with **Resume all agents**. The page keeps one copy of the switch, so both places agree, and a screen is told when it changes so it reads its tasks or schedules again. Settings → General draws the same setting, `agents.paused`, from the registry. A paused task's card reads "Background task, paused" with the server's words ("Paused: …" or "Held: …") and keeps Stop; a paused run's pill is "Paused". The schedule form has **Budget for each run, in US dollars**, empty for the person's `agents.schedule_budget_usd`, and the Budget fact says whether it is the schedule's own. Lines in `Tasks.tsx`, `tasks.css`, `Scheduled.tsx`, `ScheduleForm.tsx` and `schedules.ts`; the types and calls in `api.ts`, after `followTask`. See [unattended-spend.md](unattended-spend.md).

| Call | Function | Used for |
| --- | --- | --- |
| `GET /api/v1/agents` | `getAgentsSwitch` | The bar. |
| `POST /api/v1/agents/pause`, `…/resume` | `setAgentsPaused` | Pause all agents and Resume all agents. |

Seen in a browser on November 25, 2026, against a server built from this branch on port 7951 with a data folder inside the worktree (removed afterwards), as the test tenant: with every agent paused, a task started in a chat showed the bar and a card "Background task, paused" with "Held: every agent is paused. It starts when they are resumed."; Resume all agents started it, and its note came into the chat. On Scheduled, the bar in both states; a schedule with a budget of its own of $0.50 showed "$0.50 a run, this schedule's own"; Pause all agents marked it held with the words that say which switch may hold it; the form's budget field; Settings → General's control for the switch. At phone width the bar wraps under its words. The only console error was the sign-in probe's 401.

## Wiki upkeep (P8-06)

`src/WikiJobs.tsx` with `src/wikiJobWords.ts` and `src/wiki-jobs.css`: one folded row of the Scheduled screen, under its list, drawn once the list has loaded. Since December 3, 2026 it is drawn to the owner's canvas board ScheduledStates (decision [1013](decisions/1013-the-scheduled-screen-is-drawn-to-the-canvas.md)); before that it was a section that was always open, with a card for each job.

- **Closed**, as it starts: "Wiki upkeep", how many jobs there are ("5 jobs that keep your wiki tidy") and, in the error colour, how many cannot run ("4 jobs cannot run"). When all can run it says quietly how many are on. The counts are the server's.
- **Open**: while jobs wait only on a Waymarks token of their own, one sentence says how many, with **Connect Waymarks**. Pressing it shows the one-step setup as it was built (P8-11, decision 1009): the box that takes an administrator's Waymarks token, **Set up the jobs**, and what it did for each job. The route and what it is sent are unchanged.
- **A row for each job**: its name, its schedule in words, then either why it cannot run in the error colour ("Needs a Waymarks connection" when its token is what is missing, "Cannot run" otherwise) or its switch, with On, Off or "On, held". On a phone the three stand on lines of their own.
- **Details**, on each row, has what the row leaves out, so nothing the cards showed is lost: why it cannot run in the server's words, with the grant to give its principal, the secret to store its token as and the runbook's name; its store and the principal it appears as; its model; its budget for each run; its last run with its pill and a link to its chat; what Keystone wrote for it; its next run; and **Run now**, disabled while a run is under way or the job cannot run. A job that cannot run keeps its switch here, so one that is on can still be turned off.
- Under the rows, the sentence that says what the jobs are.

The fold's contents are kept while it is closed, so what the setup said stays. It reads the jobs again every two seconds while a run is under way or its answer is being written, and every thirty otherwise, open or closed; a change made here tells the screen, which reads its list again. The calls go through `call` in `api.ts`, which is not changed. `test/wikiJobWords.test.ts` proves the counts, the sentence, each row's state, the facts behind Details, and that the setup is called as it was. See [wiki-jobs.md](wiki-jobs.md).

| Call | Used for |
| --- | --- |
| `GET /api/v1/wiki-jobs` | The fold. |
| `POST /api/v1/wiki-jobs/setup` | Connect Waymarks: the one-step setup (P8-11). |
| `POST /api/v1/wiki-jobs/{job}/on`, `…/off` | The switch. |
| `POST /api/v1/wiki-jobs/{job}/run` | Run now. |

Seen in a browser on November 25, 2026, against a server built from this branch on port 7951 with a data folder inside the worktree (removed afterwards), as the test tenant: with no store, every job said it cannot run and why; with the built-in store, the Waymarks jobs named the store and the built-in job the missing model; its switch turned on with the pill red; in the dark theme and at phone width (375 pixels, no sideways scroll). The only console errors were the sign-in probe's 401 and the connection refused while the server was restarted.

The fold of December 3, 2026 (interface 029) has not been seen in a browser.

## Attached chats and handoff (P5-06)

The chips of the chats attached to a chat, the control that attaches one, and the handoff's button and links. The server's side is [attach-and-handoff.md](attach-and-handoff.md). There is no mockup for any of it, so it is provisional until the chat mockups cover it (P1-04); it is built from the tokens.

| Part | File | What it does |
| --- | --- | --- |
| The chips | `src/AttachedChats.tsx`, `src/attach.css` | Over the composer, a chip for each attached chat: its title, a link that opens it, its summary as the chip's tooltip, a `sensitive` mark (only a local or trusted model is given it) or an `incognito` one (no reply is given it, and its title is struck through), and a button that takes it off. The chat it continues from, after a handoff, is a copper chip that reads "Continued from …" and has no button. |
| The attach control | `src/AttachedChats.tsx` | "Attach a chat" (then "Attach") after the chips, a dashed pill that opens a picker upwards: a box that filters the person's chats by the words of their title and summary as they type, at most thirty, and a sentence on what attaching does. A pick attaches the chat and closes the picker. Disabled at `chats.attach_max`; nothing is drawn in an incognito chat. On a phone the picker is a sheet fixed at the top of what can be seen, with a Close button, and its box does not take the focus by itself: opening upwards with the keyboard raised, its box and list were pushed off the top (the owner's report, November 26, 2026). The sheet follows the visible part as the keyboard comes and goes (`visualViewport`), and its box is 16px so the phone's browser does not zoom the page. |
| The header | `src/ChatLinks.tsx`, `src/attach.css` | At the right of a chat's header, where the mockups put Share: "Continued from" and the parent's title as a link, "Continued in" and the newest handoff's title as a link (with +N for more), and **Hand off**, which is disabled while a reply streams and in an incognito chat. Hand off makes the new chat, puts it at the top of the sidebar, picks for it the model the parent would use next (sent with its first message, as a pick is), and opens it. On a phone the words go and the titles and the icon stay. |
| Shared state | `src/attached.ts` | A chat's answer of `GET /attached`, kept outside the screens so the header and the chips agree; read when a screen first asks and again when a turn of the chat ends, since a turn may have given an attached chat its summary. |
| Icons | `src/Icon.tsx` | `chatlink` (a bubble with a link) and `handoff` (out of one chat and on into the next). |
| The way in | `src/Chat.tsx`, `src/Shell.tsx`, `src/api.ts` | One line in `Chat.tsx` draws the chips over the composer, and one in `Shell.tsx` the header's links, each with its import. The calls are added to `api.ts` after the inspector's. |

Its calls, all in `src/api.ts`:

| Call | Function | Used for |
| --- | --- | --- |
| `GET /api/v1/chats/{id}/attached` | `listAttached` | The chips and the header's links. |
| `PUT`, `DELETE /api/v1/chats/{id}/attached/{other}` | `setAttached` | Attaching from the picker, and a chip's button. |
| `POST /api/v1/chats/{id}/handoff` | `handOff` | Hand off. |

Seen in a browser on November 25, 2026, against the server built from this branch on port 7961 with a data folder inside the worktree (removed afterwards), as the test tenant: the picker filtered to "ferry" and attached North ferry times as a chip; Hand off on the lighthouse walk opened a new chat with "Continued from Planning the lighthouse walk" in the header and as its chip; "What did we settle in the chat this one continues from?" was answered from the parent's summary by the recorded turn; the parent's header then read "Continued in" with the new chat's title. At phone width the header kept the titles and the icon. The only console error was the session check before sign-in. Not seen: dark theme, the `sensitive` and `incognito` marks, `too_many`.

## Memory and incognito (P6-07)

Provisional on the memory mockups (P1-06), which are not approved: built from the tokens alone. `/memory`, `src/Memory.tsx` with `src/memory.css`, is in the sidebar after Scheduled: the store's note on what forgetting does there; each space as a card, with its facts grouped by the reply they came from, a link to the chat (or "a chat since deleted"), Correct as an inline box and Forget after a question, its pages folded away, and a sensitive space's facts hidden until Show; beside them the profile, with a link to Settings → Profile, and the map. `src/Incognito.tsx`: a switch under the new-chat composer that makes the first message start an incognito chat, and a dashed copper mark at the top of an incognito chat. Leaving that chat's screen sends `POST /chats/{id}/close` a moment later (coming straight back cancels it, as React's strict mode does), and the page going sends it with `navigator.sendBeacon`. The calls are in `src/memoryCalls.ts`, apart from `api.ts`, which now exports `call`.

| Call | Function | Used for |
| --- | --- | --- |
| `GET /api/v1/memory` | `memoryOverview` | The Memory screen. |
| `POST /api/v1/memory/forget`, `…/correct` | `forgetFact`, `correctFact` | Forget and Correct. |
| `POST /api/v1/chats/incognito` | `createIncognitoChat` | The first message of a new chat with the switch on. |
| `GET /api/v1/chats/{id}/memory` | `isIncognito` | Whether a chat wears the mark. |
| `POST /api/v1/chats/{id}/close` | `closeIncognito`, `closeIncognitoAsPageGoes` | Leaving an incognito chat. |

Seen in a browser on November 25, 2026, against the server built from this branch on port 7973 with a data folder inside the worktree, as the test tenant with the built-in store: the beehives facts listed with their chat, one forgotten and one corrected, each with the server's note; an incognito chat with its mark, deleted (404) once the person went to a new chat, and dropped from the sidebar. Light and dark, and at phone width. No console errors but the sign-in check's 401 and the 404 asked for.

## Uploads (P9-02)

The composer takes files: a plus button opens the file picker, and files dropped on the composer are taken too. Each is a chip with its ending, name, size and a remove button; a file `GET /uploads/limits` refuses is not taken, with the reason. A message may be files alone. The files are uploaded when the message is sent, and the message goes with their blocks first. In the person's message an image is a thumbnail from the content route and other files are downloads; a reply that did not see an image, or that a fallback wrote to see one, has a notice above it. The inspector lists each file's text in the attachments part and has a section, Images and files. `Attachments.tsx`, `uploads.ts` and `uploads.css`; small edits in `Composer.tsx`, `Chat.tsx`, `turns.ts`, `api.ts`, `layout.ts`, `Conversation.tsx` and `Inspector.tsx`. Provisional until the workspace mockups (P1-06): built from the tokens, after the composer's "Add files or a chat" button and the attached chat's chip in `design/screens`. See [uploads.md](uploads.md).

## Projects (P9-01)

The projects screen, a project's page, the projects in the sidebar, and the project chip in a chat's header. The server's side is [projects.md](projects.md). There is no mockup for any of it (the workspace mockups, P1-06, wait on the owner), so it is built from the tokens, after the settings screens' cards and the chat list's rows, and is provisional.

| Part | File | What it does |
| --- | --- | --- |
| The projects screen | `src/Projects.tsx` (`Projects`), `src/projects.css` | `/projects`: **New project** opens a form (a name, and instructions if wanted) that makes the project and opens its page; a card for each project with its name, the start of its instructions, its chats and files and when it changed; the archived ones apart, under "Archived (n)". It replaces the placeholder. |
| A project's page | `src/Projects.tsx` (`ProjectPage`) | `/projects/<id>`: "Projects /" and the name, which opens a menu (Rename, Archive or Bring back, Delete, which asks once more and says the chats are kept); a composer that starts a chat in the project, sends the message and opens the chat; the project's chats; and on the right, Instructions (Edit, with a count against the limit), Files (Add files, each file with its size and characters, a `sensitive` switch and a button that takes it off, and the server's reason for a file it refused) and Memory (the knowledge store space its facts go to, which can be changed). On a narrow screen the right column goes under the chats. |
| The sidebar | `src/Projects.tsx` (`SidebarProjects`) | "PROJECTS", the eight changed last that are not archived, between the starred chats and the recents, with "All projects" past eight. |
| The chip | `src/Projects.tsx` (`ChatProjectChip`) | After a chat's title: the project's name in a copper chip, or "Add to project". Its menu puts the chat in a project, moves it to another, takes it out, or opens the project. On a phone it is its icon alone. |
| Shared state | `src/projectStore.ts` | The list of projects and the project each chat is in, kept outside the screens, so the sidebar, the screens and the chip agree. |
| Icons | `src/Icon.tsx` | `file`, a page with a folded corner. |
| The way in | `src/App.tsx`, `src/Shell.tsx`, `src/api.ts` | In `App.tsx`: the import, the `/projects` route's element and the `/projects/:id` route. In `Shell.tsx`: the import, the header's title for a project's page, the sidebar's group and the chip. In `api.ts`: the types and calls, after the scheduled tasks'. |

Its calls, all in `src/api.ts`:

| Call | Function | Used for |
| --- | --- | --- |
| `GET /api/v1/projects` | `listProjects` | The screen, the sidebar and the chip's menu. |
| `POST /api/v1/projects` | `createProject` | The new project form. |
| `GET`, `PATCH`, `DELETE /api/v1/projects/{id}` | `readProject`, `changeProject`, `deleteProject` | The page, and its renaming, instructions, memory space, archiving and deleting. |
| `POST /api/v1/projects/{id}/files?name=` | `addProjectFile` | Add files: each file's bytes as the body, one at a time. A file larger than the limit is refused in the page first. |
| `PATCH`, `DELETE /api/v1/projects/{id}/files/{file}` | `markProjectFile`, `removeProjectFile` | The `sensitive` switch, and taking a file off. |
| `POST /api/v1/projects/{id}/chats` | `startProjectChat` | The page's composer. |
| `PUT`, `DELETE /api/v1/projects/{id}/chats/{chat}` | `moveChat` | The chip's menu. |
| `GET /api/v1/chats/{id}/project` | `chatProject` | The chip. |

The delete button of the project's confirmation sets its colours itself (`.project-danger`), because `scheduled.css` and `chat.css` both define `.button-danger` and the later one leaves the button's text the colour of its ground; the chat's own Delete confirmation shows the same fault.

Seen in a browser on November 25, 2026, against the server built from this branch on port 7962 with a data folder inside the worktree (removed afterwards), as the test tenant: a project made from the form, two text files added, a chat started from the project's page whose turn inspector showed the project part and the files sent with the attachments, the copper chip in its header, an older chat moved in from its chip and taken out again, a file marked sensitive, and the project deleted with its chat kept and its files gone from `files/`. In dark at desktop width and in light at phone width, where the chip was made its icon alone after it crowded the header. The only console error was the session check before sign-in. Not seen: the archived state, renaming from the page, the memory space form, and a refused file.

## Artifacts (P9-03)

A card in the reply for each artifact a model made or changed, the panel beside the chat, the publish page and the Artifacts screen. The server's side, the sandbox and the screen are in [artifacts.md](artifacts.md). Provisional until the workspace mockups (P1-06): built from the tokens.

| Part | File | What it does |
| --- | --- | --- |
| The card | `src/ArtifactCard.tsx` | Drawn in the reply's steps in place of the row of a `create_artifact` or `update_artifact` call that did not fail: the title, the type and the version, and a button that opens the panel. |
| The panel | `src/ArtifactPanel.tsx`, `src/artifacts.css` | Beside the chat from 1,100 pixels wide, over it below. Version picker, Preview, Source, Compare, Restore, Download, Copy, Copy link, Open alone, the sensitive notice. Which artifact is open is kept outside the screens, as the inspector's turn is. |
| The frame | `src/ArtifactFrame.tsx` | HTML, React, SVG and Mermaid in an `iframe` with `sandbox`, its permissions the server's filtered to an allowed list that never holds same-origin; Markdown with `Markdown.tsx` and code as a code block, in the app. |
| The publish page and the list | `src/ArtifactPage.tsx` | `/artifacts/<id>` alone, outside the shell, and `/artifacts`, which replaces its placeholder. |
| The renderers | `src/sandbox/`, `vite.sandbox.config.ts` | React with Sucrase, and Mermaid, built by `npm run build` into `dist/sandbox/react.js` and `mermaid.js` after the main build; the server writes them into the sandbox's pages. Never part of the main bundle. |
| The way in | `src/Conversation.tsx`, `src/Chat.tsx`, `src/App.tsx`, `src/ApprovalSettings.tsx`, `src/steps.ts`, `src/Icon.tsx` | The card in `Steps`; one line drawing the panel; the publish page drawn in place of the shell when the address matches, and the list's route; the Approvals screen's words for the two writing tools; words for a failed or asking call; three icons. |

Its calls are in `src/artifacts.ts`, through `api.ts`'s `call`: `GET /chats/{id}/artifacts` (`chatArtifacts`), `GET /artifacts` (`allArtifacts`), `GET /artifacts/{id}` (`readArtifact`), `GET /artifacts/{id}/versions/{n}` (`readVersion`), `GET /artifacts/{id}/compare` (`compareVersions`), `POST /artifacts/{id}/versions/{n}/restore` (`restoreVersion`), and the download and sandbox addresses as links and the frame's `src`. The main page's policy is unchanged: no inline script, no `style` attribute, nothing from another site.

`npm run build` now runs three builds: the main page, then the two renderers. It still empties `web/dist/` first.

## Styles (P9-05)

The style picker in the composer and the Styles settings screen. The server's side is [styles.md](styles.md). There is no styles mockup, so both are built from the tokens, after the model picker and the settings screens, and are provisional.

| Part | File | What it does |
| --- | --- | --- |
| The picker | `src/StylePicker.tsx` (`StylePicker`, `applyNewChatStyle`) | In both composers, between the tools menu and the model picker: a pencil and the style's name, the pencil alone on a phone. Its menu, drawn with the model picker's classes, lists every style with the first two lines of its instructions, a `default` tag and a `yours` tag in the soft copper, a sentence on where the style comes from, and "Manage styles". In a chat a pick is sent at once with `PUT /chats/{id}/style` and is used from the next message; while a reply is being written the rows wait. On the new chat screen the pick is kept, for each person, and given to the chat the first message makes before the message is sent, as the tools menu does. It is read again when a turn ends, since the first turn keeps the default as the chat's own. |
| The screen | `src/StyleSettings.tsx` (`StyleSettings`) | `/settings/styles`, a tab after Approvals: every style with its instructions, "Built in" or "Yours", the default marked "Default for new chats"; **Make default** on each other style; **Edit** (an inline form) and **Delete** (with "Delete <name>" and "Keep it") on the person's own; a form that makes a new one, with its character count and the count of the person's styles against the limit. The server's refusals are shown as sentences. |
| Calls | `src/styleCalls.ts` | The eight style calls, apart from `api.ts`, as the memory screens' are. |
| Look | `src/style-presets.css` | The picker's place in the row, its menu's width and tags, the screen's rows and forms, and the delete confirmation's own colours (`.style-danger`), since two stylesheets define `.button-danger`. Not named `styles.css`, which is the app's own stylesheet. |
| The way in | `src/Chat.tsx`, `src/Settings.tsx` | In `Chat.tsx`: the import, `applyNewChatStyle` after the tools menu's switches, and the picker in the two composers' `beside`. In `Settings.tsx`: the import, the tab and its route. |

Its calls, all in `src/styleCalls.ts`:

| Call | Function | Used for |
| --- | --- | --- |
| `GET /api/v1/styles` | `listStyles` | The screen, and the new chat screen's picker. |
| `POST /api/v1/styles` | `createStyle` | The new style form. |
| `PATCH`, `DELETE /api/v1/styles/{id}` | `changeStyle`, `deleteStyle` | Edit and Delete on the screen. The list is read again after a delete, since a default that named the style goes back to the shipped one. |
| `PUT /api/v1/styles/{id}/default` | `setDefaultStyle` | **Make default**. |
| `GET`, `PUT /api/v1/chats/{id}/style` | `chatStyle`, `chooseChatStyle` | The picker in a chat, and the new chat's pick once its chat is made. |

Seen in a browser on November 25, 2026, against the server built from this branch on port 7965 with a data folder inside the worktree (removed afterwards), as the test tenant: the new chat screen's picker on Normal, the default; Concise picked there and kept by the chat the first message made, whose turn inspector listed the Style part with its tokens; a style made on the screen, made the default and shown as such by the new chat screen's picker; a name a built-in style has refused with the server's words; the style renamed from its inline form; Formal picked from a chat's picker; the style deleted after its confirmation, with the default back on Normal. In light at desktop width, and in dark at phone width, where the picker is its pencil and its menu hangs from the composer. The console's only errors were the session check before sign-in and the refused name. Not seen: a style of the person's own whose words change a real model's reply (the test tenant's recorded turns answer whatever the style), and the limit reached.

## Thinking levels (P10-17)

How hard the chat's model thinks, chosen in the composer. The server's side is [turns.md](turns.md), "Thinking levels", and [models.md](models.md), "Thinking levels" (decision [0980](decisions/0980-thinking-levels-are-the-entrys-list-and-the-chats-choice.md)). There is no mockup: it is built from the tokens, drawn like the style picker, and is provisional.

| Part | File | What it does |
| --- | --- | --- |
| The control | `src/ThinkingPicker.tsx` (`useThinking`, `EffortRow`, `EffortPage`, `applyNewChatThinking`) | Since P10-19 (decision [0996](decisions/0996-thinking-is-the-lower-part-of-the-model-menu.md)) it is not a chip of its own, and the + sheet has no Thinking row. Since P10-20 (decision [0999](decisions/0999-effort-is-its-own-page-of-the-model-menu.md)) the model menu has two pages, on a computer and in the phone's model sheet alike: the models as one card, rows divided by rules and the check at the right end, then an Effort row with the level in force and a caret; the row opens the Effort page in the models' place, with a back caret, the title Effort, the levels as one card and the thinking line. A level goes back to the models page; one that could not be saved stays with its problem. Escape and the left arrow on the Effort page go back rather than close, and focus returns to the Effort row. The menu opens on the models page. The model chip names the level after the model's name once one other than Auto is picked ("Qwen · Medium" with a light bulb; on a phone the light bulb alone). Picking a model closes the menu. The page lists Auto and exactly the levels the model the picker shows takes, from the model route's `thinking_levels` (on Auto, `auto_thinking_levels`, every level the ladder's models take), with plain names: Off, Low, Medium, High, Extra high, Max; a model that lists off and one level shows that level as "On". It is hidden for a model with no levels. A choice the model does not take shows the level it gets, checked, and the line under the menu says so ("This model does not take max, so it gets high."). In a chat a pick is sent at once with `PUT /chats/{id}/thinking`; on the new chat screen it is kept, for each person, and given to the chat the first message makes, as the style's is. It follows the model picker's pending pick through `modelPicks.ts`, so picking another model shows that model's levels before the message is sent. |
| Words | `src/thinkingWords.ts` | The names, `nearestLevel` (the server's rule), the state, the items and the line under the menu, with no imports; `test/thinkingWords.test.ts`. |
| Calls | `src/thinkingCalls.ts` | `GET` and `PUT /api/v1/chats/{id}/thinking`. |
| Look | `src/thinking.css`, the `thinking` icon in `src/Icon.tsx` | The part's rule and heading in the model menu, and the level on the model chip. |
| The model form | `src/Settings.tsx` | With `thinking` ticked, a "Thinking levels it takes" row of six boxes; none ticked is the adapter's default, and unticking `thinking` drops the list. |
| The way in | `src/ModelPicker.tsx`, `src/Chat.tsx`, `src/api.ts` | The model picker calls `useThinking`, keeps which page is shown, and draws `EffortRow` under its models and `EffortPage` in their place; `Chat.tsx` calls `applyNewChatThinking` after the style's; the new chat screen's choice carries each registry row's `thinking_levels`; the types gain the fields. |

Seen in the desktop app's browser pane on November 29, 2026, against a server built from this branch on port 7967 with a data folder inside the worktree (removed afterwards), as the test tenant: the control on "Auto" in a chat, its menu with Auto, Off, Low, Medium, High (the fake provider's test levels), Medium picked and kept by the route, a stored `max` shown as High with the line saying so; at 375 by 812 in dark, the + sheet's Thinking row with its state, its levels open in the sheet at 16px with rows of 44 and 54 pixels, the page no wider than the screen, Off picked and a message answered; the model form's levels row. Not seen: a real thinking model's reply at each level.

## Operations and Monitor (P11-03)

The Operations page and the home screen's notice. The server's side is [operations.md](operations.md). There is no settings mockup (P1-07), so the page is drawn from `design/screens/Operations.html` and the notice after the "Running now" strip of `Home.html`, with the tokens, and both are provisional (decision [0463](decisions/0463-operations-is-a-page-of-its-own-and-the-home-notice-reads-the-watch-route.md)).

| Part | File | What it does |
| --- | --- | --- |
| The page | `src/Operations.tsx`, `src/operations.css` | `/operations`: a header with **Read again**, the switch that pauses every agent, four tiles (running now, failed in the window, model calls, spend this month with its bar and "at this rate, … by the end of the month"), **Needs attention** (each crossed limit, stuck or failed task, failing model and failed schedule, with where to look), **Room to grow** (each limit with its use, a bar with a tick at its watch level, a line of its trend, its growth a day, when it fills, and a pill; then the budgets of runs under way), **Models**, **Background tasks and runs**, **Schedules** and **Recent traces**, each trace's title opening its chat with the turn inspector on its turn (`openInspector`, then the chat's address). It reads the report again every minute while the tab is shown. Tables wider than a phone scroll inside their card. |
| The notice | `src/OperationsNotice.tsx` | On the home screen, under the composer: "Running out of room", a sentence for each limit at or past its watch level, and **See Operations**. Read once when the home screen opens; nothing is drawn when no limit is crossed or the server cannot say. |
| The calls | `src/operationsCalls.ts` | `readOperations` (`GET /api/v1/operations`) and `readWatch` (`GET /api/v1/operations/watch`), their types, and the words for amounts and sizes. Kept apart from `api.ts`. |
| The way in | `src/App.tsx`, `src/Shell.tsx`, `src/Settings.tsx`, `src/Chat.tsx`, `src/Icon.tsx` | A line each, with an import where needed: the `/operations` route; a Settings row that goes to it (Operations was a sidebar row after Memory until the owner took it out on November 29, 2026, as Settings already reaches it); the notice in the new chat screen; and the `operations` icon, the pulse of the mockup's sidebar. |

Bars and trend lines are inline SVG whose sizes are attributes, coloured by classes that read the tokens (`--ok`, `--accent`, `--err` on `--sunk`), so the page has no `style` attribute and no chart library (decision [0432](decisions/0432-the-usage-bars-are-inline-svg.md)).

Seen in a browser on November 26, 2026, in the browser pane, against a stand-in on port 7942 that served the page built from this branch and answered the session and the two Operations routes from `operations.Read` and `operations.Watch` on the test tenant's data folder (inside the worktree, removed afterwards), with a week of generated snapshots, invented turns, a running task at 82% of its budget, and the test tenant's own disk watch level set to 1%: the notice on the home screen naming the disk and the task, **See Operations** opening the page with every section filled, the Settings tab going to `/operations`, in light at desktop width and in dark at phone width with no page that scrolls sideways (a hidden header word that escaped its scrolling card was fixed). The only console errors were the stand-in's 404s for routes it does not serve. The real server built from this branch was started on port 7941 with the same folder and answered 401 to both routes with no session; signing in to it was left to a person, so the page has not been seen against the real server, and a trace's link has not opened the inspector.

## Share links (P10-04)

The Share button in a chat's header, where the mockups draw it, and its popover (`ShareControl.tsx`, one line in `ChatLinks.tsx`); Settings → Shared links (`ShareSettings.tsx`, three lines in `Settings.tsx`); and the shared page at `/share/<token>` (`Shared.tsx`), which `main.tsx` draws in place of the app, so nothing asks who is signed in. The page reads the link with `credentials: "omit"`, imports nothing from `api.ts`, and draws text only: replies through `Markdown.tsx`, artifacts as source in a code block. Calls in `share.ts`; styles in `share.css`, from the tokens. Provisional: only the button has a mockup. See [share.md](share.md).

## Dictation (P10-01)

A microphone just before the send button in every composer, and a line under the text with the state, the words still being heard and why dictation stopped. The machine is `dictation.ts`, which has no imports and is tested by Node's own test runner (`npm test`, `web/app/test/`, decision [0501](decisions/0501-the-web-machine-is-tested-by-nodes-own-test-runner.md)); the hook and the two components are `DictationControls.tsx`, the look `dictation.css`, and the icon `mic` in `Icon.tsx`. In `Composer.tsx`: the import, the hook, the line under the text, the button after `beside`, `if (dictation.holdsSend()) return;` at the head of `send`, and Escape in `keyDown`. The settings are read with `listSettings`. The server now sends `Permissions-Policy: microphone=(self)`; the content security policy is unchanged. Provisional: there is no mockup of the button. See [dictation.md](dictation.md).

## Imported chats (P12-03)

Provisional on the mockups, which draw no imported chat. A chat brought in from New Keystone carries `imported` on its `Chat` ([import.md](import.md)). `Imported.tsx` draws it twice. `ImportedTag` is a small "imported" mark on the chat's row, in the sidebar (one line in `Shell.tsx`) and on the chats screen (one line in `pages.tsx`), whose tooltip says where the chat came from, how many turns it held, when, and which models answered there. `ImportedNote` is a line at the top of the chat's screen (one line in `Chat.tsx`, under the incognito mark) that says the same and, below it, the mark's note: what New Keystone recorded in the chat that Keystone counts and cannot show as steps. Both read the mark from the list of chats, which opening a chat refreshes. `api.ts` gained the `Imported` type and the field on `Chat`. Styles are in `imported.css`, from the tokens. The source passes `tsc --noEmit`. It has not been seen in a browser, and `web/dist/` is not rebuilt on the branch.

## Inline visuals (P9-04)

A chart or a diagram in a reply. `Markdown.tsx` records whether a fenced block's closing fence was found, exports `CodeBlock`, and offers each fenced block to a drawer when a screen gives one (`FenceDrawer`); with none it draws a code block, as before. `Conversation.tsx` wraps a reply's text in `<InlineVisuals streaming=…>` (`InlineVisuals.tsx`), the only place that gives a drawer, so a shared page, a task's note, a sub-agent's result and a Markdown artifact still show a `chart` or a `mermaid` block as text. A chart is checked and laid out by `chart.ts` and drawn as SVG elements; a diagram is drawn in an `iframe` with `sandbox="allow-scripts"` whose page is `GET /api/v1/visuals/diagram`, which the page talks to with `postMessage` through `visuals.ts`. `chart.ts` and `visuals.ts` import nothing and are tested by `npm test`, which now runs three files. `sandbox/mermaid.ts` gained a mode that waits for a diagram from the page that frames it. The look is `visuals.css`; sizes are SVG and frame attributes, since the policy refuses a style attribute. The content security policy is unchanged. Provisional: there is no mockup of a chart or a diagram in a reply. See [inline-visuals.md](inline-visuals.md).

## Research mode (P8-04)

The Research control beside the composer's pickers, the card of a research task under way, and the note it writes when it ends. The server's side, and what each looks like, is [research-mode.md](research-mode.md). There is no mockup for any of it: it is built from the tokens, the task card, the sub-agents' lanes and the artifact card, a first draft until the agent mockups (P1-05).

| Part | File | What it does |
| --- | --- | --- |
| The control and its line | `src/Research.tsx` (`ResearchControl`, `ResearchHint`), `src/researchCalls.ts` | A switch kept for the chat, or for the new chat screen, until the next message is sent. On, the line above the composer says what a task will run with, from `GET /research`. `sendAsResearch` starts the task with the message's words and reports that it took the message, so no turn is sent. |
| The card | `src/Research.tsx` (`ResearchCards`), `src/research.css` | Lists the chat's tasks when it opens and whenever one of its turns ends, reads each task under way about once a second, and draws its card: state, question, where it is and its spend, the plan, a lane for each part (`Lane`, from `Subagents.tsx`), the sources found, and Stop. When a task it saw under way has ended, the chat is read again. |
| The note | `src/Research.tsx` (`ResearchNote`), `src/Tasks.tsx` (`TaskNote`) | A message with the stop reason `task` whose id is a research task's `note_message_id` is drawn as the research's: its words with each citation a link (`CitationSources`), the report's card, which opens the artifact beside the chat (`openArtifact`), the sources cited, and the parts. `TaskNote` has three more lines for it. |
| The way in | `src/Chat.tsx` | The control in each composer's `beside`, the line above each composer, the cards under the conversation, one line in `sendHere` and five in `begin`. |

Its calls, all in `src/researchCalls.ts`:

| Call | Function | Used for |
| --- | --- | --- |
| `GET /api/v1/research` | `researchTerms` | The line that says what a task will run with. |
| `GET /api/v1/chats/{id}/research` | `listResearch` | The cards, and telling a research task's note from a background task's. |
| `POST /api/v1/chats/{id}/research` | `startResearch` | The message sent while the control is on. |
| `GET /api/v1/chats/{id}/research/{research}` | `getResearch` | Reading a task under way. |
| `POST /api/v1/chats/{id}/research/{research}/stop` | `stopResearch` | Stop on a card. |

A part's lane makes the sub-agents' own calls, with the task's own chat as the chat ([sub-agents.md](sub-agents.md)).

## Settings at a glance (P11-04)

The General settings screen: each setting of the registry as a name, one short line and its value, opening in place for the long explanation, the box to change it in, its default and its key. [settings-screens.md](settings-screens.md) describes it under "How General was drawn". Since P10-18 the row is `src/SettingRow.tsx` (it was `GeneralSettings.tsx`) and its stylesheet `src/settings-sections.css` (it was `settings-general.css`); `src/settingsView.ts` works out what a row shows and has the tests (`test/settingsView.test.ts`, run by `npm test` and by `verify`), and `src/SettingsParts.tsx` holds what every settings screen shares. At phone width every box under `.settings` is 16px, so a phone's browser does not zoom the page when one takes the focus, and the screens have no overlay and take no focus by themselves.

## Settings in sections (P10-18)

General, one page of about 15,000 pixels, is gone. Settings is a sidebar of eleven sections in four groups (You; Chats; Agents; Activity) beside the open section, or on a phone (and in any column under 700 pixels) the list of sections, then one section with "‹ Settings". A section shows its everyday settings first and folds the rest behind "Advanced · N settings" with a line on what is inside; System and limits ends with what is set for the whole install and the fixed rules. The search at the top of the sidebar finds any setting by its name, description, key, heading or section, Advanced and the install's included, lights the words, counts each section's results in the sidebar and fades the rest, and lets a result be changed where it is; `/` reaches it on a computer. What you changed (`/settings/changed`) lists the person's own settings that differ from their defaults, with Reset each and Reset all after one question; each section has an All / Changed switch. A setting's section follows its heading; its tier is the registry's `tier` field ([settings.md](settings.md)), given by the route. `/settings/general` goes to the section its anchor names.

Files: `src/Settings.tsx` (the sidebar, the routes, the search box and `/`), `src/SettingsSections.tsx` (a section, the results, What you changed), `src/SettingRow.tsx`, `src/settingsView.ts` (the sections and every reckoning, import-free), `src/settingsHome.ts` (the routes and the tiles), `src/settings-home.css`, `src/settings-sections.css`. Tests: `test/settingsSections.test.ts`, `test/settingsHome.test.ts`, `test/settingsView.test.ts`, all three run by `verify`'s `settings at a glance` check. [settings-screens.md](settings-screens.md) has the section map and the everyday settings; decision [0995](decisions/0995-settings-is-short-sections-with-everyday-rows-first-and-one-search.md) says why.

## The Chats screen (P4-06)

Provisional on the mockups, which draw no such screen. `/chats` is a table of every chat, in `src/ManageChats.tsx` with its calls in `src/manageCalls.ts` and its styles in `src/manage-chats.css`; `pages.tsx` gives `Chats` from it and keeps `Soon` and `Missing`. A search box over titles and messages, five filter chips, the table (a checkbox, the title with its marks, a line of what the search found or the chat's summary, messages and last activity), loading as the end of the list comes into view, select all shown and select all that match, a bar with the count and Delete while anything is selected, a confirmation that says what goes, what stays and that there is no undo, and a note afterwards naming each chat that was left. [manage-chats.md](manage-chats.md) has each part, and what the screen does on a phone: rows of a few short lines with no sideways scrolling, no box that takes the focus by itself, 16px text boxes, and a confirmation placed in the visible part of the screen.

| Route | Call | When |
| --- | --- | --- |
| `GET /api/v1/chats/table` | `chatTable`, `matchingIds` | The first page when the search, a filter or the order changes and after a delete; the next page as the list's end comes into view; the ids for "select all that match". |
| `POST /api/v1/chats/delete` | `deleteChats` | Delete in the confirmation, once for every `delete_max` chats selected. |

Seen in a browser on November 27, 2026, in the browser pane, against the server built from this branch on port 7960 with a data folder inside the worktree (removed afterwards), as the test tenant with 137 invented chats added: at 1280 pixels in light and dark and at 375 pixels in light and dark, the table with its marks, a search with its words highlighted in titles and snippets, the Imported filter, the orders by messages and by best match, the list growing to all 132 rows as it was scrolled, select all shown and "Select all 140 chats", the bar, the confirmation, and a delete of nine chats of which one, with a sub-agent at work, was left and named. At 375 pixels nothing was wider than the screen, nothing had the focus when the page opened, both text boxes were 16px, a long title took two lines with the word found in it showing, and the confirmation sat at the foot of the screen with the focus on Keep. Not seen: a real phone, so the on-screen keyboard itself; the other four filters and the order by title, which the tests cover; a selection larger than one request deletes.

## The side menu and Recents (P10-14)

After the owner's screenshots of a reference phone app (November 29, 2026), sections 1 to 3 of `docs/plan/SPEC-menus-and-settings.md`. Keystone's own tokens, words and icons; nothing of the reference app's look. Provisional: no mockup draws it.

**The side menu** (`src/SideMenu.tsx`, `src/side-menu.css`), inside the frame's `<nav className="sidebar">`; `Shell.tsx` passes it the person, the places and the toggle, and keeps its `onSignOut` prop unused for App.tsx's sake (Sign out moves to Settings in P10-16).

- The head and the six places, as before, with the Waymarks quick link on Memory.
- **Pinned**: one group, its heading a button that folds it (open or closed kept in `localStorage` under `keystone.sidebar.pinned`). The pinned projects first, each a row with a chevron that opens the project and a menu with Open and Unpin, then the pinned chats, newest first. An archived chat or project is in neither. Shown only when something is pinned.
- **Projects** (`SidebarProjects`), as before, less the pinned ones.
- **Recents**: the chats neither pinned nor archived, newest first, as many as `interface.sidebar_recents` says (a person's setting, 10 by default, read between 0 and 50; read when the menu is drawn and again on leaving Settings), then **View all ›** to `/chats`.
- Each chat row: a small icon for its kind (a chat, a chat in a project, a background task's or scheduled run's chat, a sub-agent's chat), the title, the imported tag, and a dot: a ring while it answers, a copper dot while it has a reply this browser has not seen. A … at its end on hover or focus, a long press (450 ms, a touch screen) or a right-click opens the row menu; a touch screen has no …. The kinds are not in the chats list, so the menu reads the chats table (`chatTable`, the newest page, and the starred page when a pinned chat is not known yet) for chats it does not know, and again when a row's menu moves a chat or the projects change (decision [0967](decisions/0967-the-side-menu-reads-kinds-from-the-chats-table-and-unread-from-this-browser.md)).
- **The foot** (decision [0965](decisions/0965-the-side-menus-foot-floats-over-the-list-with-the-initial-and-new-chat.md)): a round button with the first letter of the person's first name, which opens Settings, and a copper **New chat** pill. It is `position: sticky` at the menu's bottom edge, translucent (`--sunk` at 72 % with a backdrop blur), so the list scrolls beneath it.

**The row menu** (`src/RowMenu.tsx`), one component for the side menu and the Recents screen (decision [0966](decisions/0966-one-row-menu-with-a-card-of-the-last-reply.md)). Drawn into the body over a scrim: beside its row on a wide screen, across the screen near its row over a blurred scrim on a phone. A card with the kind, the title and the opening lines of the last reply (read with `openChat` when the menu opens; `openingLines` takes the formatting marks out and cuts at 180 characters), and under it: Pin or Unpin, Rename, Share, Add to project (Move to project when it is in one), Archive or Unarchive, and Delete in red. Rename, Share (the view, Make a link, the address once with Copy), the project list (with Take it out of) and Delete (which says there is no undo) open in the same card with Back. Escape steps back, then closes. Pin, rename, archive and delete keep the shared chats list up to date at once. Two shapes Icon.tsx lacks, archive and share (and Select chats' box with a tick), are drawn in RowMenu.tsx, so the shared icon file is not changed by two items at once.

**Unread** (`src/seen.ts`): what this browser has seen of each chat, the time of its last message when it was last open, in `localStorage` under `keystone.seen` (at most 500 chats) with `keystone.seen.since`, the moment it started keeping track, so nothing is lit the first time. The open chat is seen as its replies come. Nothing of it goes to the server.

**The Recents screen** (`ManageChats.tsx`, `manage-chats.css`; decision [0968](decisions/0968-recents-is-a-list-with-views-in-a-menu-and-the-chips-behind-it-on-a-phone.md)): the title Recents (the view's name beside it when it is not All), New chat, and a **…** that opens Select chats, then the views All, Pinned and Archived with a check on the current one (on a phone also Sort and filters). The search box stays. The filter chips (Imported, In a project, Tasks, Sub-agents; Starred left the chips, as Pinned is a view) and the sort are under it on a wide screen and behind the … on a phone. Each row: the kind, a pin mark, the title, then "New · 14 minutes ago" or "Yesterday" (`ago` and `rowLine`), the project's name, what the search found, the marks on a wide screen, the dot, and the row's …. Select chats shows the checkboxes, Select all shown, and a bar with Clear, Archive (Unarchive in Archived) and Delete. The Archived view lists archived chats only, each with Unarchive and Delete.

**Archive and project pins** are P10-13's server side, built in parallel. `src/archiveCalls.ts` is the spec's file byte for byte and is not changed here. A server before P10-13 refuses `archived` in a chat's PATCH as a body it does not take, and the archived filter of the table: the menu, the bar and the Archived view then say "This Keystone's server does not keep archived chats yet." (`setChatArchived` in RowMenu.tsx). Pinned projects show once the server returns `pinned`.

The rules are in `src/sideMenuRules.ts`, which imports nothing, so Node's test runner runs `test/sideMenuRules.test.ts` against it and against `settings/interface.json`: the recents limit, Pinned, the initial, the kinds, the line, unread, the opening lines and the views. Decision [0969](decisions/0969-star-becomes-pin-on-screen-and-the-api-keeps-starred.md) says why Star became Pin on screen only.

**The owner's side menu boards** (decision [1015](decisions/1015-sub-agents-chats-are-under-the-chat-that-started-them.md), the boards "Side menu, sub-agents tucked under their chat" and "Phone menu, 44 px rows"):

- **A sub-agent's chat is under the chat that started it.** The server names the parent as `parent_chat_id` on each `Chat` ([turns.md](turns.md)). `tuckSubagents` in `sideMenuRules.ts` splits the list into the rows of their own, which Pinned and Recents are made from (so the recents limit counts rows), and, for each parent, its sub-agents' chats, the one made first at the top. A chat that started sub-agents has a count at its row's end (`side-subs`, "3 sub-agents in this chat" to a screen reader) that opens them under it: indented, with a line down their left, 13 pixel text, the sub-agent icon, and the title without the "Sub-agent: " the server puts before it (`tuckedTitle`). Closed until asked, for this page only; the open chat's parent opens by itself (`parentIn`, `withOpen`). One level only: a sub-agent's chat whose parent is archived, not in the list, or itself under another chat is a row of its own, so nothing is hidden two folds down.
- **The Agents row says how many are running**: "1 running" in the soft accent at its end (`nav-count`), and nothing when none is. `chats.tsx` reads `GET /agents` whenever it reads the list, with no timer of its own, and `runningCount` adds `working` (background tasks and scheduled runs at work) and `subagents` (sub-agents not ended) ([unattended-spend.md](unattended-spend.md)). A count that cannot be read stays as it was.
- **Headings in sentence case**: Pinned, Projects and Recents at 12 pixels, where they were capitals. A project's page keeps its own heading.
- **Rows 44 pixels tall on a phone**: `--row-h` on `.sidebar`, 36 pixels and 44 at 760 and under, used by every row, the count button and the Waymarks quick link. On a phone the head has Search and Close, each 44 pixels; the round frosted magnifier is gone.
- **The initial is a solid round**: `--key` with the letter in `--page` (dark stone on a light page, ivory on a dark one), and a copper ring under the pointer and while Settings is open. It was frosted glass.

Not seen in a browser: built from the boards and checked by `test/sideMenuRules.test.ts`, `npm run check` and `npm run build` only.

Seen on November 29, 2026, in the browser pane, against the server built from this branch on `127.0.0.1:7962` with a data folder inside the worktree, as the test tenant with fourteen invented chats and two invented projects added: at 1280 by 800 in light, the side menu with Pinned, Projects, ten recents and View all, the foot, and a pinned chat's menu with its last reply's opening lines; in dark, Recents with its … menu, and Select chats with a chat selected and the bar. At 390 by 844 in light, the drawer, scrolled, with the foot over the list, a row's menu across the screen from a right-click, its Delete step and a delete; in dark, Recents with the … menu (Sort and filters among it) and the Archived view saying the server does not keep archived chats yet. Archive, in the menu, said the same. Not seen: a real phone's long press, a pinned project (the server cannot pin one before P10-13), an unread dot (the fake provider's replies were not run here), and a screen reader.

## The composer on a wide screen

One pill, after the owner's canvas boards "Composer on a wide screen" and the home board (December 2026). Decision [1012](decisions/1012-the-wide-composer-is-one-pill-with-one-plus-menu.md). `Composer.tsx`, `PlusMenu.tsx`, `composer-pill.css`.

- **The pill**: a round +, the box ("Message Keystone"; a project's says "Start a chat in …"), the microphone and a round send button. The form is one wrapping flex box, as the phone's is: the row's buttons join it through `display: contents` and `order` puts the box between them. It grows with what is typed. Enter sends and Shift with Enter makes a new line, said on the box's title.
- **The + menu** (`PlusMenu`): "Add to your message", then Files or photos, Use my location, Attach a chat (in a chat) and Research; under a rule, Connectors, Style and Model. `Composer` takes them as `beside`, `settings` and `model`. Each control draws itself as a row through `useSheet()`, the same code as the phone's + sheet, and its picker opens under its row while the others step aside. The menu opens under the + where the window has the room and over it where it has not (`menuOpensUp` in `composerSheet.ts`, from the menu's own height), is never taller than that side, and stays in the page while closed. Escape closes an open picker first, then the menu, and puts the focus back on the +; the arrow keys move between rows.
- **Chips inside the composer** (`chips`): the chats attached to this one (`AttachedChats`, chips only), and `ResearchChip` while Research is on: "Research, up to $5.00" with a button that turns it off and the rest of the terms on its title. `ResearchHint`, the paragraph above the composer, is drawn on a wide screen only when every agent is paused or as many research tasks are under way as there may be.
- **Incognito** is `IncognitoPill` at the right of the new chat's header (`Shell.tsx`); while it is on, the line that says what it means is under the greeting.
- **The line under the composer** is `composerNote`: what will answer ("Auto picks the model." or "Harbour model answers."), then "Keystone can make mistakes, so check what matters against its sources." The new chat screen reads what will answer from the model picker's store (`useShownChoice` with the new chat's key).

Seen in a browser against a local server as the test tenant: journal, interface 028, which also lists what was not seen.

## The composer and header on a phone

At 760 pixels and under (where the sidebar is a drawer), the composer and a chat's header are drawn for a thumb, after the owner's example of another app's composer (November 27, 2026). The "where it was" column of the table below is the wide screen before decision 1012; what a wide screen draws now is the section above. Decision [0590](decisions/0590-on-a-phone-the-composer-and-header-controls-are-rows-of-a-sheet.md). Provisional: there is no mockup of either.

| What | Where it was | Where it is on a phone |
| --- | --- | --- |
| Attach files | The `+` icon in the composer's row | "Files or photos", a row of the sheet the round `+` opens; its state is how many files are ready |
| Attach a chat | The dashed "Attach a chat" pill over the composer | "Attach a chat", a row of the `+` sheet; its picker opens in the sheet. The chips of chats already attached stay over the box, compact; with none, nothing is drawn there |
| Research | The search icon in the composer's row | "Research", a row of the `+` sheet: on or off, and a tap switches it and closes the sheet |
| Connectors | The plug and its count in the composer's row | "Connectors", a row of the `+` sheet ("1 of 2 on"); its switches open in the sheet, and flipping one leaves the sheet open |
| Style | The pencil in the composer's row | "Style", a row of the `+` sheet with the style's name; its list opens in the sheet |
| The model | The model picker before the microphone | A chip beside the `+`, with the model's short name (what is in brackets at the end of its label goes); its menu hangs from the composer |
| Microphone and send | Square buttons at the right of the row | Round 44-pixel buttons at the right; send in the copper accent |
| Share, Hand off, the project, "Continued from", "Continued in" | Buttons, a chip and links in the header | Rows of the chat's menu, a sheet behind one `...` button at the right of the header (since P10-15 the same menu as on desktop: see "The chat's menu, find and outline" below); Share's popover and the project's menu open in the sheet |

- **The sheets** (`PhoneSheet.tsx`, `phone-sheet.css`) rise from the foot of what can be seen, kept by `visualViewport` as the attach picker's is, over a scrim. Escape, a tap outside, and a choice close them; a control's row is the head of its own picker, and the other rows step aside while it is open. They are drawn into the body, outside the composer's form, and stay in the page while closed, so each control keeps what it read.
- **How a control gets there**: it asks `useSheet()`; inside a sheet it draws a `SheetRow` (icon, name, state) in place of its button and calls `done()` when a choice is made. The words of each state and the model's short name are `composerSheet.ts`, tested by `test/composerSheet.test.ts`.
- **The sheet stays open while the file picker is.** An iPhone draws the picker's own menu (Photo Library, Take Photo, Choose Files) beside the row that was tapped. When "Files or photos" closed the sheet at once, the menu was left floating over the chat (the owner, November 29, 2026; a first fix that laid the file box over the `+` did not move it on a real iPhone). Now the row opens the picker and leaves the sheet open, so the menu hangs from its row; the sheet closes on the file box's `change` (a file chosen) or `cancel` (the picker dismissed), or a tap on the scrim.
- **The header** is the menu button, the title (ellipsised, with the room), and `...`; every control is 44 pixels. While the chat is renamed, the box takes the `...` button's room. Since P10-07 it floats over the page: see below.
- **Nothing takes the focus by itself on a phone** (the composer used to take it when a chat opened), and every text box is 16 pixels, so the browser does not zoom. Every target in the header, the composer, the chips and the sheets is at least 44 pixels.
- **The way in**: `Composer.tsx` takes the model picker as `model`, apart from `beside`, and draws the phone's row and sheet; `Chat.tsx` passes `AttachChatRow` in `beside`; `Shell.tsx` draws the chat's menu button (`ChatMoreButton` in `ChatMenu.tsx`, P10-15; it was `ChatMenu` in `ChatLinks.tsx`) in place of `ChatLinks` and the project chip; `AttachedChats.tsx` shares its picker (`ChatPicker`) between the pill and the row; `AttachButton`, `ResearchControl`, `ConnectorMenu`, `StylePicker`, `ShareControl`, `ChatProjectChip` and `ModelPicker` have their phone branch; `Icon.tsx` has `more`.

Seen in a browser on November 27, 2026, in the desktop app's browser pane, against the server built from the branch on port 7983 with a data folder inside the worktree (removed afterwards), as the test tenant with two invented connectors added: at 320, 375 and 430 pixels in light and dark, a chat with the header's sheet and the `+` sheet open, and Attach a chat, Connectors and Style opened in it. By a script in the page at each: nothing wider than the screen, no two header controls overlapping, no target under 44 pixels in the header, the composer, the chips or the open sheet, every box 16 pixels, and nothing focused after the page loaded. By hand: Style set to Concise, a chat attached from the sheet, a connector switched off, Research on and off, a file attached and sent with a message, the model's menu, a share link made and turned off, Hand off, and the two "Continued" rows. At 1280 pixels the composer and the header were as before. Not seen: a real phone (so not the on-screen keyboard), the microphone's own listening (pressing it would have asked for the microphone), and the photo picker itself (its click was caught by a script and a file given to it).

### The phone layout (P10-07)

The owner asked for the interface to be more like another app's phone screens (five pictures, November 27, 2026). Keystone took the layout and feel and kept its own mark, name, tokens and fonts. At 760 pixels and under only; desktop is as before. Decisions [0610](decisions/0610-the-phone-composer-is-one-element-idle-as-a-pill-and-expanded-as-a-card.md), [0611](decisions/0611-on-a-phone-the-header-is-round-controls-floating-over-the-page.md) and [0612](decisions/0612-on-a-phone-message-actions-are-icons-and-a-persons-wait-for-a-tap.md). Provisional on the owner's phone.

| Part | On a phone |
| --- | --- |
| Header | No bar and no border: a round menu button on the left (opens the drawer); a centred pill with the chat's title and, under it in small quiet text, its project; a pill on the right with the `...` button. A turn's working mark is not here: it is the turning mark at the foot of the reply (below), as the owner asked on November 27, 2026, since the other app's ring up there shows usage, not work. Translucent `--raised` with a blur behind, solid where the browser cannot blur. The conversation scrolls beneath, with a fade at the top. `Shell.tsx` (`float-header`), `ChatTitle` with `phone`. |
| Working mark | While a turn runs, the foot of its reply shows three copper arcs in the mark's three coppers turning round its keystone (`Spinner.tsx`, `.reply-spinner` in `chat.css`), with "Thinking" beside it until anything is written; after that the steps and the text say what is happening and the mark alone shows the turn is not done. It replaces the square dot and "Keystone is answering", on every width. When the reply's last thing is a running step (thinking or a tool call) or a note that it is waiting or connecting again, the mark starts that line instead of sitting under it, so the working and its words are one line; a thinking step's caret moves to the line's end (`SpinMark`). With reduced motion it stands still. |
| Usage ring | On a phone, a chat's action pill holds a ring beside the ... button (`UsageRing.tsx`, `usage-ring.css`) that fills as the month's spend nears the monthly cap: green on track, copper near the cap, red at it or when the cap does not read. It reads `GET /api/v1/usage` for this month on the way in and each time a turn in the chat ends. A tap opens a Usage sheet: close, read again, and a way to Settings, Usage; a card for this month (percent used, a bar, the spend against the cap, the day it starts again) and one for the memory pass's reserve. The sums are `usageShare.ts`, tested in `test/usageShare.test.ts`. No mockup: after the owner's example of another app, provisional. |
| New chat | The mark and "Good afternoon, Test" (the first name) in the middle of the free space; the composer at the foot as in a chat; Incognito is a round eye-off button at the top right (`IncognitoButton`, `aria-pressed`, the soft accent when on, and a line under the greeting). |
| Composer | Idle (empty, not focused, nothing attached): one pill, `+`, "Message Keystone", the microphone and send. Focused, or holding text, files or dictation: the card, the box over `+`, the model's chip, the microphone and send. One element in both (`is-idle` on the form), so the focus stays in the box; `composerExpanded()` decides. |
| The note under the composer | Gone on a phone. "Keystone can make mistakes..." is at the foot of the model's sheet; the model is on its chip. The test tenant's notice stays under the composer: "Test tenant: recorded test replies". |
| Message actions | Icons only, 44 pixels, each with an `aria-label` and a `title`. Under a reply: copy, keep in context (P10-15; it was pin), inspect. Under the person's own message: nothing until the bubble is tapped (a second tap hides them); a pinned one keeps them. |
| Messages | The person's a rounder bubble on the right (20-pixel corners, 16-pixel text); the reply full width, no bubble. |

- **Where the code is**: `Composer.tsx` (the state, the fold 120 milliseconds after the focus leaves, the row's `mousedown` that keeps the box focused), `Chat.tsx` (`Start` on a phone, the note, the `ResizeObserver` that keeps the end of the chat in view as the composer grows), `Shell.tsx` (`float-header`, `Working`), `ChatTitle.tsx` (`TitleProject`), `Incognito.tsx` (the new chat's incognito store and `IncognitoButton`), `Conversation.tsx` (`Said`), `MessageActions.tsx` and `Markdown.tsx` (the words in an `action-label` span), `ModelPicker.tsx` (the footnote), `Icon.tsx` (`menu`), `composerSheet.ts` (`composerExpanded`, `phoneGreeting`, `saidActionsShown`, `phonePlaceholder`, `footnote`) and `phone-sheet.css`.
- **Not in a media query**: the float header and the composer's states are keyed to classes the script adds at the phone's width (`.main.is-phone`, `form.composer.is-phone`), the same `useNarrow()` that chooses the markup.

Seen in the desktop app's browser pane on November 27, 2026, against the server built from the branch on port 9181 with a scratch data folder, as the test tenant: at 390 by 844 in dark and light, the new chat (idle, focused, incognito on), a chat in a project (idle, focused, with text and the focus gone, the title's menu, renaming, the `+` sheet, the model's sheet with the footnote, a message sent, a person's message tapped), the drawer and the Chats page; at 320 by 700 a chat. By a script: nothing wider than the screen, no target under 44 pixels in the header, the composer or under the messages, the box 16 pixels, nothing focused after a load. At 1280 by 800 the header, the composer, the note, the Incognito pill and the worded actions were as before. Not seen: a real phone, so not the keyboard, the blur on Safari or the safe areas; the spinner during a real turn (the test tenant's replies are too quick; it was drawn by hand in the page to check its place).

### The phone pass (P10-05)

Every screen looked at in a browser at 390 pixels wide, and again at 360 and 430, in dark and light, on December 20, 2026. The list of screens, with what was seen on each, is in the item (`docs/plan/items/P10-05-phone.md`). How a phone reaches Keystone, at home and from outside, is in [phone.md](../runbooks/phone.md). The rules it left, which a new screen keeps to:

- **Pressed with a finger: 44 pixels.** At 760 pixels and under `.button`, `.input` and `.icon-button` are at least 44 (`src/styles.css`). A control with a size of its own says its phone's size in its own stylesheet.
- **A text link alone on its line is pressed over 44 pixels and does not move.** Padding above and below makes the press taller, and the same margin, negative, takes the room back (`.approval-toggle`, `.lane-link`, `.mem-link`, `.sched-open` and others). A link in a table's cell has the padding alone, which adds no height to its row. A link inside a sentence is left as the sentence draws it: taller, it would cover the lines above and below.
- **No words under 12 pixels.**
- **Nothing is wider than the screen.** A grid's columns are `minmax(0, 1fr)`, since a text box asks for about 250 pixels of its own, and a long address breaks (`overflow-wrap: anywhere`). A table too wide scrolls in its own box; on the admin's People, Open and Disable stay in view at its right.
- **What scrolls holds its own off-screen words.** `.offscreen` words are placed out of the flow, against the nearest placed box. The chat's list was not one, so they made the page around it as tall as the conversation, and a swipe could move the composer away and leave the list still. `.chat-scroll` is now `position: relative`. This may be what was left of the chat locking on the owner's iPhone (decision 1005).
- **A sheet goes with its screen.** The chat's menu and the outline close when the chat's screen goes (`leaveSheets` in `src/chatTools.ts`, from `src/Outline.tsx`). Swiping back with the outline up had left it open, over the chat, the next time. On a wide screen the outline is a panel and stays.
- **The home indicator and the keyboard.** The page does not ask for the whole screen (`viewport-fit` is not set in `index.html`), so the browser keeps it clear of the home indicator and the `env(safe-area-inset-*)` in the stylesheets are 0; they are there for the day it is set. A sheet follows `visualViewport`, so it stands above the keyboard.

`test/phoneRules.test.ts` holds the sizes as each stylesheet says them, and `test/chatTools.test.ts` the closing of the sheets. Node draws no page, so a size as drawn is not tested.

Not seen: a real phone. The browser's keyboard was stood in for by a shorter `visualViewport`. The browser pane was hidden and drew nothing inside a frame, so an artifact's preview and a drawing in a reply were measured by their boxes and not looked at.

## The chat's menu, find and outline (P10-15)

The spec's section 4 (`docs/plan/SPEC-menus-and-settings.md`), after the owner's screenshots of another app's chat menu and conversation outline (November 29, 2026), in Keystone's own words, tokens and icons. No mockup draws any of it: provisional on the owner's look on his phone. Decisions [0970](decisions/0970-one-chat-menu-the-same-rows-on-desktop-and-phone.md) to [0974](decisions/0974-star-becomes-pin-and-a-messages-pin-becomes-keep-in-context.md).

| Part | What it is |
| --- | --- |
| The menu | One list of rows on both: New chat, Pin (or Unpin), Find in chat, Conversation outline, Share, Rename, Hand off, Add to project (or Move, with the project's name), Archive (or Unarchive), and Delete in the error colour, which asks first in the menu's place. On desktop a panel under the title, opened from the title or from a `...` at the header's right; on a phone the sheet, opened from the `...` or the title, with Continued from and Continued in as rows at its foot. Share's popover and the project's choices open inside it. An incognito chat has only New chat, Find, the outline, Rename and Delete (decision 0971). |
| The desktop header | The title (with the pin before it when the chat is pinned), the project chip, the links Continued from and Continued in, Share, and the `...`. Hand off is in the menu now, not the header. |
| Find in chat | A bar under the header (on a phone it floats under the round controls): a box, the count ("3 of 12", "No matches"), up and down, close. Enter and Shift+Enter step, Escape closes. Every match is lit in the soft accent and the current one in the full accent, with `CSS.highlights` over the text as drawn (decision 0972). Ctrl+F or Cmd+F opens it while a chat is open, unless `interface.find_shortcut` is off; a second press while its box has the focus is the browser's (decision 0973). |
| The outline | A panel beside the conversation on desktop (the conversation makes room at 1100 pixels and wider), a sheet on a phone. A close button, a search box "Words from a message" that narrows the rows (case and accents ignored), and a row for each message: the first letter of the person's first name in a soft-accent circle, or Keystone's mark; "You" or "Keystone"; its time, "8:47 AM, Nov 23", with the year when it is not this year's; and its first line, or the stretch around the words searched for. A tap scrolls to the message and lights it for two seconds (outlined instead, with reduced motion); on a phone the sheet closes first. |
| An archived chat | Stays open after Archive, with a note at the top: out of Recents, and a new message or Unarchive brings it back. Built against P10-13's contract (`archiveCalls.ts`, the spec's file byte for byte). |
| Words | Star is Pin on the chat's screens (the API keeps `starred`); a message's pin is "Keep in context", with a bookmark icon (decision 0974). |

- **Where the code is**: `chatMenuItems.ts` (the rows for a state), `chatFind.ts` (folding, `findIn`, `holds`, `step`, `keep`, `countWords`, `isFindKey`), `chatOutline.ts` (`outlineEntries`, `plain`, `narrow`, `lineFor`, `letterOf`, `timeWords`): plain functions with no imports but types, tested by `test/chatMenuItems.test.ts`, `test/chatFind.test.ts` and `test/chatOutline.test.ts`. `chatTools.ts` holds what is open for the chat on screen (the menu and its opener, the rename box, the find bar, the outline) and `showItem`, which scrolls to a `data-item` and lights it. `ChatMenu.tsx` (`ChatMenuPanel`, `ChatMoreButton`, `ArchivedNote`, the handoff), `FindBar.tsx`, `Outline.tsx`, `chat-tools.css`.
- **The way in**: `Shell.tsx` draws `ChatMoreButton` on a phone; `ChatLinks.tsx` draws it at the desktop header's right; `ChatTitle.tsx` opens the menu and holds the rename box; `Chat.tsx` draws `FindBar` over the conversation, `ArchivedNote` at its top and `Outline` beside it, with the person's name from `App.tsx`; `Conversation.tsx` puts `data-item` on each message and `layout.ts` gives each item its time (`at`); `PhoneSheet.tsx` exports `SheetScope`, so a control draws its sheet row in the desktop panel; `Projects.tsx` names the project's row Add to project or Move; `MessageActions.tsx` has Keep in context; `Icon.tsx` has `newchat`, `outline`, `archive`, `keep` and `up`.
- **The setting**: `interface.find_shortcut` (bool, true, each person), read once a page.

## Suggestions on the new chat screen (P10-21)

Under the new chat's composer, up to four quick buttons the server picks: "Reconnect Google", "Run my morning brief", "Continue …", "Ask my wiki", "Start a research report". The rules, the route and the row are in [suggestions.md](suggestions.md); decision [1000](decisions/1000-suggestions-are-rules-over-what-is-kept.md). Provisional on the owner's look: there is no mockup file for the row.

- **Files**: `src/Suggestions.tsx` (the call, `GET /api/v1/suggestions`, and the row), `src/suggestionRules.ts` (what the page works out, import-free), `src/suggestions.css`. Test: `test/suggestionRules.test.ts`.
- **The Start screen** in `src/Chat.tsx` puts the row under the composer and the line under it on a wide screen, and over the composer, wrapped, on a phone (decision 1012); it leaves it out while the new chat is incognito.
- **The composer** takes a `fill` prop, `{ text, n }`: a new `n` puts the text into an empty box, never over what was typed, and gives it the focus with the caret at the end. "Ask my wiki" uses it; "Start a research report" turns the Research control on the same way the control's own button does.
- **The settings**: `interface.suggestions_show` (bool, true, each person) is an everyday row under Chats and styles, headed "New chat"; the install's switch and bounds are in [suggestions.md](suggestions.md).

Seen in the desktop app's browser pane on November 29, 2026, against the server built from the branch on 127.0.0.1:7963 with a data folder inside the worktree (removed afterwards), as the test tenant in its lighthouse chat: see the journal entry, interface 017, for what was seen and what was not.
## The API it calls

Every server call is in `src/api.ts`. The shell's routes are described in [api.md](api.md), and the chat and turn routes in [turns.md](turns.md).

| Call | Request | Answer |
| --- | --- | --- |
| `GET /api/v1/signin/people` | | 200 `{"listed","people":[{"id","name"}]}`. Needs no session. |
| `POST /api/v1/session` | `{"tenant","password"}` | 200 `{"person":{"id","name"},"session":{...}}` and the session cookie; 401 refused; 429 wait |
| `DELETE /api/v1/session` | | 200 `{"signed_out":true}` |
| `GET /api/v1/session` | | 200 `{"person":{"id","name"},"session":{...}}`; 401 not signed in |

The chat screen's calls. The shapes are the contract's, and are not repeated here.

| Call | Function | Used for |
| --- | --- | --- |
| `GET /api/v1/chats` | `listChats` | The sidebar and the chats screen. Read at sign-in and after every turn ends. |
| `POST /api/v1/chats` | `createChat` | The first message of a new chat. |
| `GET /api/v1/chats/{id}` | `openChat` | Opening a chat, and reading it again when a turn ends. |
| `PATCH /api/v1/chats/{id}` | `renameChat`, `starChat` | The chat's menu. One field in each call. |
| `DELETE /api/v1/chats/{id}` | `deleteChat` | The chat's menu. |
| `POST /api/v1/chats/{id}/turns` | `sendMessage` | Sending a message with `{"text"}`, and `{"text","model"}` when the person picked a model, and reading the reply's stream. The turn's id is read from `X-Turn-Id`, or from the first `turn` event. |
| `GET /api/v1/chats/{id}/turns/{turn}/events` | `followTurn` | Coming back after a dropped stream, with `Last-Event-ID`, and joining a turn from its first event, with none. |
| `POST /api/v1/chats/{id}/turns/{turn}/stop` | `stopTurn` | The stop button. |

The model picker's calls are in its own section above: `GET /chats/{id}/model`, `GET /chats/{id}/turns/{turn}`, and `model` in the send body.

The contract's other routes are not called yet: `GET /chats/search` and `POST /chats/{id}/select`. Nor are `edit_of`, `retry_of` and `blocks` in the send body, or `starred`, `limit` and `offset` on the list.

`tenant` in the sign-in request is the tenant id of the person picked from the list. The session is an HttpOnly cookie the server sets; the page never sees or stores a token.

How the app reads an answer:

- A network error, a 405, a 200 that is not JSON, or a 404 whose body has no code or the code `no_route`: the server is not ready. At sign-in the app shows that state with a "Try again" button. On the chat screen the part that could not be read says so.
- A 404 with any other code, such as `not_found`: the chat, message or turn is not in this person's record. The chat screen says the chat is not here.
- A 401 on any chat call: the session has ended, and the app shows sign-in.
- An answer that is not a success carries the API's error body. Its `error` is written for a person and is shown where a call is refused: a title that is too long, an empty message.
- `queue_full` (429) on a send: the chat already has messages waiting.
- 401 on the session read: signed out, show sign-in. 401 on sign-in: wrong password.
- 429 on sign-in: too many wrong passwords, wait and try again.

## Routes in the browser

The app routes in the browser (decision [0071](decisions/0071-client-side-routes-are-real-paths.md)). `cmd/keystone/serve.go` answers a `GET` or `HEAD` for a path that has no file extension, is not under `/api`, and is not a file in `web/dist/` with the page, so reloading on `/chats` works. A missing file such as `/assets/gone.js` stays a 404, and so does an unknown path under `/api`.

## What comes next

- The rest of the chat screen: see "Not built yet" above. Edit, retry and the branch switcher come first, since the contract already has their routes.
- The chat screen run again against Keystone's own routes, once P4-03 is merged, with a reply slow enough to stop and to drop.
- Passkey sign-in in the browser, once `signin.passkeys` is proven (see [signin.md](signin.md)).
- A standing check that rebuilds `web/dist/` where Node is present and fails if the result differs from what is committed (decision 0005).
- Bundled font files.
- For the model picker, three changes in the chats lane's `internal/turn`, none needed for it to work:
  - Say in `ModelChoice` that the chat is held, and mark each model a held chat may not be sent to. The picker would then read it from the route, show it before any turn is refused and in every browser, and the mark in local storage could go.
  - Answer a new chat's model choice from the server, for example `GET /chats/model` with no chat. The new chat screen would then stop working the choice out itself, and the test tenant would see its one model there too.
  - Say `key_present` in `ModelInfo`, so the chat's own route is enough without reading the registry.

## Caching

Files under `/assets` carry their content's hash in their name and are sent with `Cache-Control: public, max-age=31536000, immutable`. Every other built file keeps its name from build to build (`index.html`, `keystone.css`, `theme.js`, `mark.svg`) and is sent with `Cache-Control: no-cache` and an `ETag` of its content, so a browser asks again each time and keeps its copy only when nothing changed (`cmd/keystone/serve.go`, `TestHandlerTellsBrowsersWhatToKeep`). Before this, a phone kept an old stylesheet after a release, and light mode went on showing the dark tile (November 27, 2026).

The page itself names each of those files with its content's version, as `/keystone.css?v=<version>` (the first 24 hex digits of its SHA-256, the same as its `ETag`). The server writes the versions into `index.html` once per binary, for `/` and every interface route. So a release gives the stylesheet and `theme.js` new addresses, and no cache between the server and the phone can go on serving the old ones, Cloudflare's included, whatever it does with `no-cache`. A request that names the current version is sent as `immutable`; an old or missing version is sent with `no-cache` (`TestThePageNamesTheStylesheetByItsVersion`). The page is still `no-cache`, so a reload always fetches the new names. Asked for by the owner on November 27, 2026.

On a phone the model picker opens as a sheet from the foot of the screen, like the composer's +, with rows of at least 48px (`ModelPicker.tsx`, `.model-sheet` in `model-picker.css`). Opening upward from the chip, its menu ran off the top of the new chat screen (the owner's report, November 27, 2026).

## Location per message (P10-06)

A "Use my location" control, asked for by the owner from his iPhone so a model asked about the weather need not ask which city he is in. A tap asks the browser for the position once; the position, rounded, goes with that one message and no other. The server's side is in [turns.md](turns.md), "Location per message". Decisions [0600](decisions/0600-a-location-travels-as-a-field-of-the-send-body-and-is-kept-beside-its-message.md) to [0603](decisions/0603-the-position-is-asked-for-on-a-tap-once-and-rounded-in-the-page.md). Provisional: there is no mockup, and the owner has not used it on his phone.

| Part | File | What it does |
| --- | --- | --- |
| The pure part | `src/location.ts` | Reads `location.share`, `location.decimals` and `location.timeout`; `askPosition` is the one call to `getCurrentPosition` (low accuracy, no cached position, the setting's wait), and rounds before it returns; every word the control shows. No imports, tested by `test/location.test.ts` with a stand-in geolocation (`npm test`). |
| The control | `src/LocationControl.tsx` (`useLocation`, `LocationButton`) | On a desktop a small map-pin button just after the attach button; on a phone a row of the `+` sheet, "Use my location", with its state ("finding…", "about 1 km", "needs a secure page") and the hint on a line under it. `tap` is the only place a position is asked for: never on load, never watched. A second tap while the browser is asked stops waiting. On a page that is not secure the control is dimmed with its reason and never asks. |
| The chip | `src/LocationControl.tsx` (`LocationChip`) | Over the box, beside the files' chips: "Location: about 1 km" with a remove button (44 pixels on a phone), "Finding your location…" while the browser is asked, or why there is no position, in plain words for a refusal, no position, a timeout, and a browser without geolocation. |
| The mark | `src/LocationControl.tsx` (`LocationMark`), `Conversation.tsx`, `layout.ts`, `turns.ts` | "Sent with location", small and muted, under the person's bubble, from `location` on the message in the record, and from the send itself until the record has it. Its title is the line the model was given. |
| The inspector | `src/LocationControl.tsx` (`LocationSection`), `Inspector.tsx` | A section, Location, with the line each call of the turn carried before the person's words. |
| The way in | `Composer.tsx`, `Chat.tsx`, `Projects.tsx`, `turns.ts`, `api.ts` | The composer's one send passes `location.take()`, which hands over the rounded position and lets it go, so the next message has none; `onSend` and `send` take it as a third and fifth argument; `sendMessage` adds `location` to the body only when there is one, so a plain message's body is as before. On a phone a location waiting, being found or refused counts as something held for `composerExpanded` (P10-07), so the composer opens as the card and the chip, a full line above the box, shows. |

The hint says where it goes: "Sends your approximate location (about 1 km) with this message only, to whichever model answers it, hosted models included." The server now sends a second `Permissions-Policy` line, `geolocation=(self)`, beside `microphone=(self)` (decision [0602](decisions/0602-the-position-is-allowed-by-a-second-permissions-policy-line.md)); the content security policy and every other header are unchanged. The look is `location.css`, from the tokens; the icon is `location` in `Icon.tsx`.

The settings, in `settings/location.json`, lane `location`, each the person's own:

| Setting | Default | What it does |
| --- | --- | --- |
| `location.share` | true | The composer has the control; off, it is not drawn and the server refuses a located message |
| `location.decimals` | 2 | Decimals kept, one of 1 (about 11 km), 2 (about 1 km), 3 (about 110 m), 4 (about 11 m) |
| `location.timeout` | 10s | How long the browser may take to find the position; 0s waits as long as the browser does |
| `location.line` | "The person's approximate location: {latitude}, {longitude} (rounded to about {distance}), shared with this message." | The line the model is given before the person's words |

Seen in a browser on November 27, 2026, in the desktop app's browser pane, in a tab of its own, against the server built from the branch on `127.0.0.1:7986` with a data folder inside the worktree (removed afterwards), as the test tenant, with `navigator.geolocation` replaced by a script in the page that answers an invented point in the open Atlantic (no real position was read). At 1280 pixels in light: no ask on load; a tap asked once (low accuracy, no cached position, 10 s) and drew the chip "Location: about 1 km"; the recorded bakery message sent with it got its reply, the chip went, the bubble had "Sent with location" with the line as its title, the record held `12.35, -45.68`, 2 decimals and the line on that message only, and the inspector's Location section showed the line; a refusal, a timeout and a browser without geolocation each gave their words, the last also dimming the button with its reason; the chip's remove button removed it; the next message had no mark and no location. In dark at 1280 the chip and the mark. At 375 pixels in light and dark: the `+` sheet's row "Use my location" with the hint under it, 52 pixels tall, its state "about 1 km" after a tap, the chip with a 44-pixel remove button, a message sent from there with its mark and its inspector section, nothing wider than the screen. `GET /` answered `Permissions-Policy: microphone=(self), geolocation=(self)`. The only console error was the sign-in probe's 401. Not seen: a real phone or a real position (so not Safari's own permission prompt, nor a real refusal or timeout), and a page that is not secure (127.0.0.1 counts as secure; the Node tests cover it).

Since P10-08 the control is drawn only when `location.composer_control` is on too (off as shipped), and the browser may also be asked by a pending `location_request` from `get_location`, through `LocationRequests.ts`. The card with three answers, Settings → General → Location, and the page's answer are in [location.md](location.md), "On the screen".

## Auto (P14-04)

Provisional on the chat mockups (P1-04): there is no mockup of Auto, so it is drawn from the tokens like the picker's rows and the reply's actions. The server's side is in [turns.md](turns.md), "Auto", and [router.md](router.md).

| Part | Files | What it does |
| --- | --- | --- |
| Auto in the picker | `src/ModelPicker.tsx`, `src/modelPicks.ts`, `src/auto.css` | While the person has a ladder (`ModelChoice.ladder`), Auto is the first row of the menu, with "Keystone picks the model and the effort for each message, from n models" and an `auto` tag, checked when the chat is on Auto (`ModelChoice.auto`). The chip says Auto. On a phone the model sheet draws the same menu body, so Auto is there too, and the chip's short name is "Auto". A pick of Auto is kept like a model's under the name `:auto`, which no registry name has, and goes with the next message as `auto: true`; a model picked in a chat on Auto goes as `model` and takes the chat off Auto. The menu's foot says which: "Sent with your next message: the chat goes on Auto", "Sent with your next message. It takes the chat off Auto", or, on Auto, that each message is routed afresh and which step the last one used. The new chat screen reads `router.ladder` and `router.auto_default` from the settings to offer it before there is a chat. `held` comes from the model route. |
| The model line | `src/AutoParts.tsx` (`RouteLine`, `RouteNotice`), `src/layout.ts` | Since December 2, 2026 (decision 1005) the last line inside the reply's open work box, no longer under the reply; only the notice stays under it. Since decision 1014, on Auto: "Answered with model, picked by Auto", with Keystone's reason as its hover text and a "How Auto chose" link that opens the inspector at the verdict; the effort and the step are in the verdict. When the local machine was not answering, a notice above it: "The local machine is not answering, so a model that is not on it wrote this reply." It reads `Message.route`, and the `route` event while the reply arrives (`Live.route` in `turns.ts`). |
| Try a stronger model | `src/AutoParts.tsx` (`StrongerButton`), `src/turns.ts` (`stronger`), `src/api.ts` (`strongerTurn`) | Beside Copy, Pin and Inspect on a reply on Auto below the top step. It calls `POST .../turns/{turn}/stronger` and follows the stream as a send; the chat is read again when it ends, and the new reply, on its own branch, is the one shown. A refusal (`no_stronger`, `not_auto`) is shown under the reply in the server's words. |
| The verdict in the inspector | `src/AutoParts.tsx` (`VerdictSection`), `src/Inspector.tsx` | "How Auto chose the model": the step and effort chosen, the reason, whether a decision model or the rules alone decided and why, the verdict's step, probability and effort (and "moved up"), the facts it was shown, the notice, and whether a stronger model was asked for afterwards. |
| The words | `src/autoWords.ts`, `test/autoWords.test.ts` | Every sentence above and when the button is offered, with no imports, run by Node's own test runner (`npm test`). |

Seen on November 27, 2026, on a server on this machine (port 7931, a data folder of its own) with the test tenant's recorded ladder switched on: a hard message answered on the large step with its footnote, an easy one after it back on the small step with "switched from", Try a stronger model writing it again on the middle step, the inspector's verdict, and at 375px wide the composer's chip saying Auto and the model sheet offering Auto first, a model picked there turning the chip to that model. Not seen: the local machine's notice and a held chat's refusal in the browser (proven in `go test ./internal/turn`), and a branch switcher between the two replies, which the chat screen does not have yet.

## The admin's router policy (P14-05)

The picker on a computer and the phone's model sheet (`ModelPicker.tsx`, one menu body) reflect the policy the server enforces ([router-policy.md](router-policy.md)): a model outside `ModelChoice.allowed` is greyed and disabled with the line "Your admin has not allowed this model to be picked by hand."; while Auto is required (`may_switch_off` false with a ladder) the model rows are hidden, Auto is the only row, and one line says why. The new chat screen reads `router.allowed_models` and `router.may_switch_off` from the settings route as it reads the ladder. `modelPicks.ts` lets go of a pick the choice no longer allows, so it is never sent; a refusal that comes all the same shows the server's sentence as the turn's problem (`turns.ts`). A chat on Auto shows no "There is no model to answer" warning (`Chat.tsx`). The words are in `policyWords.ts`, tested by `test/policyWords.test.ts`. Provisional on the owner's answers A1 to A5 and the chat mockups (decision [0725](decisions/0725-the-picker-greys-a-model-and-hides-the-rows-when-auto-is-required.md)).
