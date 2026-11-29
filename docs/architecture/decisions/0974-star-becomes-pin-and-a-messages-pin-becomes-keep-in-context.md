# 0974. Star becomes Pin on the chat's screens, and a message's Pin becomes "Keep in context"

November 29, 2026 · decided in P10-15

## The question

The spec renames Star to Pin everywhere on screen, with the API keeping `starred`, and relabels a message's own Pin (P5-02, which keeps the message in every call) "Keep in context", so Pin means one thing. Which screens does P10-15 change, and what of the icons?

## The decision

- **The chat's screens**: the menu's Pin or Unpin, and the mark beside a pinned chat's title, which is now the pin icon with the title "Pinned". The side menu's group and the Recents screen are P10-14's, which renames them there.
- **A message's pin** is labelled "Keep in context", "Kept in context" once on, with its own icon, a bookmark (`keep` in `Icon.tsx`), so the pin icon too means only the chat's pin.
- **Nothing on the server changes**: the chat's field stays `starred`, the message's pins stay pins in the record and the routes.

## Why

- Two different things named and drawn alike would leave a person unsure which one they set.

## What it costs

- The code and the API say star and pin where the screen says Pin and Keep in context; the comments say which is which.