# 1011. The large arch behind the greeting, and the double rule under the wordmark

December 3, 2026 · decided in the interface lane, on the owner's word that day

## The question

Decision [1010](1010-the-app-loads-inside-its-own-frame.md) built the loading frame to mirror the app's home as it was, and so left out two things the canvas board draws: the large arch behind the greeting, and the double copper rule under the mark and the wordmark at the head of the side menu. The owner saw the release and said those two are the parts he likes.

Do they go on the loading frame alone, or on the home screen and the side menu too?

## The decision

**Both, in both places.** The canvas draws them on the home screen and the side menu as well as on the loading board, and a loading frame that showed an arch the home screen then took away would be the jump decision 1010 was avoiding.

- **The arch.** `Arch` in `web/app/src/Mark.tsx`: the mark's three arches and its keystone as an open doorway, in the mark's own token colours, at 35 percent. The new chat screen (`Start` in `Chat.tsx`) and `HomeLoading` draw it behind the greeting, in place of the small mark that stood beside it. On a wide screen it is as tall as the window has room for, up to 350 pixels (`--arch-h` in `chat.css`), the greeting stands inside it, and its feet run down behind the composer. On a phone it is as wide as the screen and the greeting stands in its doorway (`phone-sheet.css`).
- **The rule.** A 3 pixel double rule in the middle copper under the mark and the wordmark, in the side menu's head (`side-menu.css`), so in the loading frame and in the real menu alike.

The composer is still the app's card, not the canvas's pill, and its words are still its own.

## Why

- **One screen, loading and loaded.** The arch does not move or change when the person arrives; the bar under it becomes the greeting.
- **The rule over the fade.** On November 29 the head became a fade with no bar and no line. The owner's word of December 3 is later and about this detail; the fade stays and the rule is drawn inside it.
- **Token colours.** The arch wears the mark's classes, so the dark theme has its own coppers and its ivory keystone with nothing more to keep in step.

## What it costs

- The greeting and the composer sit lower on a wide screen than they did, by the room the arch takes above the greeting.
- A long name runs over the arch's legs, at the arch's 35 percent. The canvas draws it so.
- The small mark beside the greeting is gone from the new chat screen. The mark is still at the head of the side menu.

## What would change it

The home screen built to the rest of the canvas: the pill composer, Incognito in the header, the line under the composer.
