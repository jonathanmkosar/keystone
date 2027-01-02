# 1131. The admin offers Waymarks, and each person chooses

Date: 2027-01-02
Status: accepted. It changes who gets one in decision 1107; the rest of that decision stands.
Item: P12-06

## Context

Decision 1107 gave a Waymarks to each person with no memory as soon as the admin turned the switch on, and to nobody else. So a person with a memory already could not have one without an address and a token of their own, and a person without one was not asked. The owner asked for it to work as Google does: set up once in Admin, and each person decides whether to use it.

## Decision

The switch offers it. A person has one when they choose it, whatever store they had.

**The choice is the knowledge store.** `knowledge.adapter` set to `waymarks`, with no address of the person's own, means the one Keystone runs. There is no second setting that could disagree with it. Another store is the way back: the instance stops, its folder stays.

**Use Waymarks acts at once.** The button waits for the instance to run and answer before the store is changed. Without that, a chat in between would have no memory to read.

**The switch holds without a restart.** The keeper always runs, and reads the switch at every look.

**The wiki jobs' agents are made with it.** Setting a job up asks for an administrator's token, and the one of an instance Keystone runs is in the vault, where the person never sees it. The jobs are still off until switched on.

## Consequences

- The first wish, one for everyone from their first day, is still there: the admin sets what each person's Knowledge store starts as.
- The admin's page does not say who uses it.
- Turned off, a person who uses it has no memory to read until it is on again. The page says so before.
- A person who leaves keeps two stores. Only the one they use is added to.

## Not chosen

- **A setting of its own for the choice.** Two settings would say one thing.
- **Moving what Keystone remembers as part of the choice.** It can take minutes and hold things back, so it stays the step it is, offered right after (decision 1072).
