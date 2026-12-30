# 1115: What the model may do to a brief

December 30, 2026.

P22-13 lets a model order the brief, and P22-14 lets the person turn things down. These are the points the spec left open.

**The model orders; code decides what stands.** It is asked `brief.prepare_before` ahead and its order is kept in memory. At the brief's time code gathers the lines afresh and applies the order. What came since stands after what the model placed. What is overdue or due stands even when the model left it out.

**A number the model was not given, or one twice, refuses the whole order.** Then the brief is in code's order. The model's own words are used only for what came in, and only when every name and number in them was in the line.

**What came in is told once.** The day whose brief had it is kept with it. A line nobody pressed does not come back the next day: a promise in it is on the list by then, and the message is still in the mailbox.

**Three dismissals count by sender, not by sender and kind of line.** The spec has "of the same kind from the same sender". All that comes from a sender is of one kind, news. A sender the person said should have been here is never turned down by itself.

**"Should have been here" is stronger than every rule.** It takes the sender off the list of those turned down, and no rule files that sender again. A model may still file a message.

**A chat about a line is held as its message is.** It is marked as holding content from outside and, for mail and the calendar, as sensitive. So only a local or trusted model answers, and a tool that changes something asks.

**A notice for today says nothing of what it is.** It goes through Apple. More than `brief.today_max` in a day are in the brief and ring nobody. Quiet hours drop the notice and not the line.

**`brief.over_tunnel` is not built.** The spec has the page hide the brief when it is opened through the tunnel. The chats already show the same mail and calendar there, and the owner reads Keystone from the phone away from home, where the switch would hide the brief by default. It is a question for the owner in `STATE.md`.
