# 1000. Suggestions are rules over what is kept, picked by the server

December 2, 2026 · decided in P10-21

## The question

The new chat screen was a greeting and a composer. The owner reviewed mockups on his "Keystone UI audit fixes" canvas, liked a row of quick buttons under the composer, such as "Run my morning brief", and asked for them to be wired in, with thought given to which prompts Keystone suggests by itself. What does Keystone suggest, who decides it, and what may a button do?

## The decision

- **Rules, not a model.** The suggestions are picked by rules over what Keystone already keeps: connectors, schedules and their runs, chats, the knowledge store setting, research. No model is called to make them, so the screen costs nothing, opens at once, and never suggests something that is not so.
- **The server picks, the page draws.** One route, `GET /api/v1/suggestions`, answers the list for the signed-in person: each suggestion's kind, where it came from, its label, a sentence, and what pressing it does. The rules are one plain function, `suggestions.Pick`, over facts; the page holds no rule but two that are the page's own: it shows none while the new chat is incognito, and it opens only paths inside Keystone.
- **The order is by who is waiting.** First what needs the person (a connector whose sign-in is gone, a scheduled run that failed today, a run waiting for an answer), then a scheduled task to run now, then the chat to carry on, then the standing ones for what is set up. The most shown, four, cuts from the end.
- **A button never sends.** It opens a screen or a chat, starts a scheduled run the person named by pressing it, puts a starter in the composer, or turns Research on. A run now is recorded as the person's, as on Scheduled.
- **What needs the person goes to the fix.** "Reconnect Google" opens Settings, Connectors, and "Morning brief failed" opens Scheduled, where the run says why. Neither starts a chat about it.
- **Only a chat the person started is carried on.** A sub-agent's chat, a task's, a scheduled run's, a wiki job's and a research task's own chat are never offered, nor an archived or incognito one.
- **A Google tool call that finds the sign-in gone now keeps it on the connector.** Before, only Check on Settings did, so the button would have appeared only after the person had already gone looking.
- **A run that waits for an answer counts as needing the person.** It was not in the ask's examples; it is the plainest case of the rule.
- **One switch for the install, one for each person**, and the most shown, how recent "continue" reaches, the label's length and the wiki starter are settings.

## Why

- A model call on every visit to the home screen would be paid for before the person has asked anything, and a local one would hold the screen. What a person most often needs next is already in the record: something broke, something is due, something is unfinished.
- Rules in the server are tested once and serve every client; the phone and the computer draw the same list.
- A suggestion that sent a message would spend and act on a guess. Filling the composer leaves the choice with the person.

## What it costs

- The rules know only what is kept. A signed-in browser site whose sign-in ended is not offered, because nothing records it; an admin's shared connector is not offered, because the person cannot fix it.
- "Today" for a schedule that runs every hour is a blunt test: once it has run today it is not offered again.
- A schedule's name is put in a label by a rule of thumb for capitals, so a name that starts with a proper noun, as "Yahoo roster", reads "my yahoo roster".
- A sign-in that is gone is read from the words of the connector's kept problem, compared with the package's own errors. A typed column would be surer and needs a migration.

## The next step, left out on purpose

Suggestions learned from what the person often asks first: a local model reading the opening messages of their chats and proposing a few, shown as a fifth kind after the rules', and the person pinning the ones they want kept and dismissing the rest. It needs a place to keep pins and dismissals, a job that runs on the local machine only, since it reads the person's words, and a way to say a learned one apart from a rule's. The route's shape leaves room: a new `kind` and the same actions, and a page that leaves out a kind it does not know.
