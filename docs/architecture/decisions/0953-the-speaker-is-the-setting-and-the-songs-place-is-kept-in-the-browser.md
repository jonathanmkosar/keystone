# 0953. The speaker button is the person's setting, and the song's place is kept in the browser

November 29, 2026 · decided in P10-12

## The question

The item says the speaker choice is remembered, sound off is a person setting, where the song was left is remembered in the browser, and nothing about the wait goes to the server. Where is each kept?

## The decision

- **The speaker button changes `interface.wait_sound`**, the person's own setting, through the settings route, as a change in Settings would. The choice holds on the next wait and in the person's other browsers, and Settings shows it as changed.
- **Where the song was left is kept in `localStorage`** under `keystone.wait.song`: the song's id and a line number. When a wait ends, the line after the one showing is kept, so the next wait goes on from there even after a wait of a second. A song the list no longer has, or a line it no longer has, starts at the first line of the first song.
- Nothing else about a wait leaves the browser: not the words shown, not the lines sung, not how long it lasted.

## Why

- The item makes sound a person setting; two places to keep one choice would disagree.
- The song's place is about this browser's last wait, of no use to anyone else, and the item puts it in the browser.

## What it costs

- A press of the speaker is a settings change, so it is recorded as settings changes are. That is the setting, not the wait.
- A browser that keeps nothing (private windows) starts each wait at Dashing through the snow.
