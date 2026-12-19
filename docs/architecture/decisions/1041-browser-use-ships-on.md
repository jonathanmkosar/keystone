# 1041. Browser use ships on

December 19, 2026 · decided by the owner, built in P10-24 · changes decision 0585

## The question

Decision 0585 shipped browser use off, for each person to switch on. The owner's agent then told him it had no browser. He wrote: "Keystone should default to all user experience, so it should be more permissible, so web search should be enabled, all the stuff should be enabled out of the box, update and default all that for me".

## The decision

**`agents.browser_use` ships on.** It is still each person's own switch, and switched off it works as before: no tool is offered and no browser starts.

**Nothing about what asks changes.** A click that buys, books, sends, posts or deletes, typing of personal data, and every click on a signed-in site still ask.

**Web search cannot ship on in the same way.** It needs a key from a search service, and no key belongs in a committed file. With the browser on, the agent searches with it, and since P10-24 it can save a key it fetched.

**The other switches that ship off stay off, each for its own reason:** the scheduled Waymarks and compile jobs run on a clock and need a store set up; passkeys and Cloudflare Access are bound to one install's address; the wait sound is a taste; the composer's location button is hidden because the agent reads the position itself. `knowledge.adapter` is put to the owner as a question in `STATE.md`: it is where memory is kept, and "none" is its neutral default.

## Why

- The owner decides what his system does out of the box, and he has.
- A capability a person must find a switch for is one the agent denies having. P10-22 gave the agent words for the off state; on as shipped removes the state for most people.
- The browser's own guard is unchanged: an empty profile, no sign-in but the ones the person gives, blocked hosts, and the approval rule on every side effect.

## What it costs

- **Every person of an install gets a browser they did not ask for.** Each can switch it off.
- **A turn offers seven more tools,** a few thousand tokens in every call. On a model with an 8,192-token window that left no room for the chat: the `sub-agents` check in `verify` failed until `agents.browser_min_window` (16000 as shipped) kept the tools from a model that small. A person on a small model has no browser until they pick a larger one or lower the setting.
- **The `browser` check in `verify` and two tests held the old default.** They now hold the new one, and prove the off position by switching it off. What they check about the off position is the same.
