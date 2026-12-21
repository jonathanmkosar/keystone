# 1078. A screen has a chat open when it reads the turn, or the app says so

December 20, 2026 · core lane, P22-04

## The question

A notice goes only when no screen of the person's has the chat open (P22-04, step 3). The server has never known which chat a page or the app shows. How does it know?

## The decision

Two signs, either enough:

- **A stream of the turn is being read** when the card is asked or the reply ends. The turn runner already counts the readers of each turn's stream (`readers`, for `get_location`). The web page and the app read a turn's stream while they show its chat, so this needs nothing new from either, and it covers the web page, which has no device row.
- **The app says it is open on the chat**: `PUT /api/v1/me/devices/{id}/state` with `{"open": true, "chat_id": ...}` as it comes to the front, as the chat on screen changes and every minute while it stays there, and `{"open": false}` as it goes to the background. It is kept in the device row (`app_open`, `open_chat`, `seen_at`) and holds for `notify.open_for`, 90 seconds as shipped, so an app that was killed without a word is taken as away soon after.

A phone at the front on another chat still gets the notice; the app decides how to show it.

## What it costs

- A notice can come a little late or be missed in one case: the app went away without saying so less than `notify.open_for` ago. Ninety seconds is short enough to matter little.
- The web page does not say which chat it shows when no turn streams. A page left open on a chat that then gets a task's result is not counted as open, and the phone gets the notice. That is the safe side.

## What would change it

Web push (decision 1077's later second sender): the page would then call the same state route with a device of its own.
