# 1114: What the quick pass believes

December 30, 2026.

P22-11 lets a small model read mail anyone may send. These are the points the spec left open.

**A line that does not hold is replaced, not asked for again.** The spec has a name or number that is not in the message refuse the line. A model that made one up once does so again. So the verdict stays and the line becomes "Dana Fields wrote: The form", which is always true.

**A letter's facts are compared only with the same sender's.** The ledger closes a fact when a later one replaces it (decision 1113). If any mail could do that, a stranger's letter could put out of date what the person said. So a fact from mail is only ever shown beside earlier facts from that sender's address.

**A silent model is told from a bad message by a second message.** When a call fails, the next message is tried. If that is answered, the first call's failure counts as one of its tries. If not, no model answers: nothing is counted, and the mail waits `signals.model_retry`.

**A reply files what waited for it.** The spec has a sent reply close the "you owe a reply" row in State. No model is asked for such rows. The line in the brief is that row: once the person has written in the thread, its earlier messages are filed with "You replied." A promise in them stays open, since answering is not doing.

**A change the person made in the calendar is not news.** Only what somebody else arranged or changed goes in the brief.

**It gives way to every reply being written**, not only to those by a local model. Which model a turn ends up on can change midway, and a minute's wait costs the mail nothing.
