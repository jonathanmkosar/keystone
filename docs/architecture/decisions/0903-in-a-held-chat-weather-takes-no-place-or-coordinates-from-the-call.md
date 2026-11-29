# 0903. In a held chat, weather takes no place and no coordinates from the call

November 29, 2026 · decided in P7-11, on the owner's assumed answer

## The question

`STATE.md` asks: should weather work in a chat held for sensitive content? Recommended and assumed: "Yes, with coordinates only: the position from `get_location` or the home place, never a typed place." Are coordinates the model writes into the call "coordinates only"?

## The decision

- In a chat held for sensitive content (`recall.Held`; a chat whose mark cannot be read counts as held), a call that gives a place **or coordinates** is refused with a sentence that says why and to call again with neither. Nothing is sent.
- A call with neither answers for the person's position as `get_location` finds it, or their home place (decision 0902). The home place's name may be looked up there: it is the person's setting, not words from the chat.
- Decision 0252 is unchanged: web search and fetch stay off in such a chat.

## Why

- Coordinates in a call are as much the model's words as a place's name: a planted page, or the chat's own content, could have the model spell something out in them, a little at a time. "Nothing from the chat is sent" holds only if the call's own place and coordinates are not used.
- The person's own position and home place are the cases the owner named, and need nothing from the call.

## What it costs

- In a held chat the weather is only for where the person is or lives. Asking about another city there needs a new chat.
- A person who has not allowed `get_location` for their account and set no home place gets no weather in a held chat; the answer tells them which setting to set.

## If the owner answers otherwise

Accepting coordinates that match the position `get_location` gave in the chat, or the home place, is a small change in `weatherWhere`.
