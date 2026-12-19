# 1045. The agent asks, and the person's answer opens a site the list closes

December 19, 2026 · decided in P10-26

## The question

The agent's browser refuses the hosts on `agents.browser_blocked_hosts`, an install setting an admin changes. The owner's agent met it, had nothing to do about it, and told him so. He asked: "Can you add a tool so we can do it". What should the tool change, and on whose word?

## The decision

**`browser_allow_site` lists the site in the person's Signed-in sites.** Since P10-09 a listed site's names are off the block list for that person alone. The tool uses that and adds nothing beside it.

**Only the person's own answer runs it.** It asks under every policy but `never`, it cannot be set to `always`, and no leave for a task names it.

**The install's list is not the tool's to change.**

## Why

- The way to open a blocked site for one person was already built, checked and on a screen. A tool that reaches it is a few lines; a tool that edits an install setting would let one person's chat change what the browser opens for everyone on the install.
- The block list is a protection. A tool that weakens it must not run on a model's word, or on a standing policy set once and forgotten. His answer to a card that names the site is his own act, each time.
- Fixed rule 2: a page can tell the agent to call the tool. It cannot answer the card.

## What it costs

- **A card each time.** One site, one card. There is no "allow every site".
- **The browser starts again** when a site is allowed, since it read the list as it started. The page it had open is gone, and a sign-in to a site that is not listed goes with it.
- **The site appears under Signed-in sites** though nobody has signed in to it. That screen is where a listed site is forgotten, so it is the right place, with a name that fits less well.

## What was not chosen

- **A tool that edits `agents.browser_blocked_hosts`.** See above.
- **Opening the site for the one chat or the one task.** It would need a second list beside the one that exists. If he wants a site closed again he forgets it.
- **No tool, and a link to the setting.** That is what he was sent to do, and what he asked not to be.
