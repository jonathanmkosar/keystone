# 1010. The app loads inside its own frame

December 3, 2026 · decided in the interface lane, on the owner's ask that day

## The question

While the app found out who was signed in, it showed a card in the middle of an empty page: the wordmark and "Loading." The side menu said "Loading." while it read the chats. The owner's canvas of December 2026 has a board for this, "Loading, in the real frame": the side menu with its places and bars where the chats will be, the header, and the new chat screen with a bar for the greeting, the composer and the quick buttons' places. He asked why it was not in the app. It had not been built.

The canvas draws the loading frame around a home screen the app does not have yet: a large arch drawn behind the greeting, a composer that is one pill, "Message Keystone" in it. What does the loading frame mirror, the canvas's home or the app's?

## The decision

**The frame the person is about to use, as the app draws it today, with bars where its words will be.** `web/app/src/Loading.tsx` and `loading.css`.

- **While the app finds out who is signed in**, `LoadingFrame` is drawn in place of the card: the sidebar's head, the five places, "Loading your chats" over six bars, a round place for the initial and New chat; the header with the page's own title; and the page. On the new chat's path the page is that screen's shape: the mark, a bar for the greeting, the composer's box with its own words and round places for its buttons, and four places for the quick buttons. On a phone it is the phone's shape: the floating menu button and the composer as one pill. On any other path the page is five bars down the reading column, and an open chat's header has no title yet.
- **While the side menu reads the chats**, `ChatsLoading` stands where "Loading." did, and the Recents heading waits for the chats.
- **While the quick buttons are read**, `SuggestionsLoading` keeps their places under the composer, so they do not push in a moment later.
- Nothing in the loading frame can be pressed. Its rows are not links.
- The bars are still, and every colour is a token.

The places and the header's titles moved from `Shell.tsx` to `places.ts`, so the two frames cannot drift apart.

## Why

- **It mirrors the app, not the canvas, where the two differ.** A loading frame that showed the arch and the pill and then gave way to the small mark and the card would jump twice in a second. When the home screen is built to the canvas, the loading frame follows it in the same change.
- **The composer's own words.** The box says what the real one will say, "How can I help you this afternoon?" or the phone's "Message Keystone", so nothing changes under the eye when the person arrives.
- **No movement.** The canvas draws still bars. A shimmer asks for attention the wait does not deserve, and a still bar is the same for a person who asked for less motion.
- **Not pressable.** Before the session is known there is no person to open a page for, and a press would land on a sign-in page or on nothing.

## What it costs

- A person with no quick buttons sees four places that then go. They are there for under a second.
- A person who is signed out sees the frame for a moment before the sign-in page. Before, they saw the card for the same moment.
- The chat screen still says "Opening the chat." while a chat is read, and the other screens still say "Loading." in their own places. The canvas has no board for those.

## What would change it

The home screen built to the canvas: the arch, the pill composer and its placeholder come to the loading frame with it. A board for a chat that is opening.
