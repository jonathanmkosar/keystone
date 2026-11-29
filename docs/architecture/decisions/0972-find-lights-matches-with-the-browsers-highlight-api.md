# 0972. Find in chat lights its matches with the browser's highlight API, over the text as drawn

November 29, 2026 · decided in P10-15

## The question

Find in chat must light every match in the messages, step up and down, and count them. The messages are Markdown, code, tables and inline visuals drawn by several components. Where is the text searched, and how is a match lit without breaking what draws it?

## The decision

- **The text as drawn.** Each drawn message carries `data-item`, its item's key. `FindBar.tsx` walks the text nodes of each, joins them, and asks `findIn` (`chatFind.ts`) for the matches, so a phrase that runs across bold and plain text is found. Buttons, icons, the actions under a message and anything hidden from a screen reader are not searched. A closed step is not drawn, so it is not searched.
- **Case and accents ignored**: each character is folded on its own (decomposed, its marks taken off, lower-cased) with a map back to the original, so a match is lit over the letters as written.
- **Lit with `CSS.highlights`**: one highlight for every match in the soft accent, one for the current match in the full accent. Nothing is added to the messages' markup, so React and the components that draw a message never see it. A browser without the API still counts and steps, and scrolls each match into view, unlit.
- **Found again** when the words change and whenever the conversation does, such as a reply arriving; the current match keeps its number where it can, and the conversation is only scrolled when the person types or steps, never while a reply streams.

## Why

- Wrapping matches in marks would mean changing what every message component draws, and would fight React's own updates.
- Searching the record instead of the page would find words in steps the person cannot see and miss text a visual draws.

## What it costs

- Words inside a closed step, a folded box or a collapsed visual are not found until it is opened.
- The highlight API is recent: Chrome and Edge 105, Safari 17.2, Firefox 140. Older browsers find without lighting.