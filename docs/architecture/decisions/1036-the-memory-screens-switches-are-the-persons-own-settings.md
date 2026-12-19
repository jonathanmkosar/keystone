# 1036. The Memory screen's switches are the person's own settings, and sensitivity has no switch

December 19, 2026 · decided in P6-12

## The question

The owner's reference for the Memory screens has a short list of switches beside the pages: use what is kept in chats, make memory from chats, and include sensitive topics. Keystone already has on-and-off settings for memory, in Settings under Memory and knowledge. Does the Memory screen get switches of its own, and which?

## The decision

**The Memory screen shows three switches, and each is a setting that already exists.** Recall (`knowledge.recall`), Remember from chats (`knowledge.memory`) and Chat recaps (`chats.recap`). A switch reads and keeps the person's own value through the settings routes, as Settings does. Nothing new is stored and no route is added.

**The names and lines come from the settings registry.** The screen writes none of its own.

**A switch that would not work is not shown.** One the registry does not have, that is not on-or-off, or that this person may not change is left out.

**There is no switch for sensitive topics.** What is sensitive is said a group at a time (decision 1035), and where sensitive content may go is fixed rule 3, which no setting turns off.

## Why

- A second place to store the same choice would let the two disagree. One setting, shown twice, cannot.
- The registry's words are checked for length and plainness by `verify`, and a person who reads Settings and Memory should meet one name for one thing.
- A switch for "include sensitive topics" would read as a way round fixed rule 3. Keystone keeps sensitive facts when the person has a sensitive space to keep them in, and that is set by marking a group, not by a switch.
- Chat recaps is the nearest Keystone has to "search and reference chats": the recap is what a past chat is found by.

## What it costs

- **Three rows more on a screen that is already long.** They sit at the foot, under the pages.
- **The screen asks for every setting to show three.** The settings route has no narrower read. It is one call when the screen opens.
- **A person who turns Recall off still sees their pages.** The switch says what chats use, not what is kept.
