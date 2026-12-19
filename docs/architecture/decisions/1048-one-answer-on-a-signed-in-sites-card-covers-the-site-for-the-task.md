# 1048. One answer on a signed-in site's card covers the site for the task

December 19, 2026 · decided in P10-29

## The question

The owner: "I need the streamlined experience, not a approval card never ending." On a signed-in site every click and typing that changes something asks (decision 0853), and `verify`'s checks on fixed rule 2 hold that. A setting that let those steps run failed the checks and was taken out (agents 044). `allow_task` covers an errand with one card (decision 1043), but only if the model asks for it, and his did not. How does an errand on a signed-in site become one card without loosening a check?

## The decision

**The card for a plain click or typing on a signed-in site has a third answer, "For this task".** The call runs, as with Approve, and the person's answer is a leave for that site: plain clicks and typing there run without asking for `agents.task_leave_lasts` in that chat.

**It is the leave of decision 1043 and nothing new.** The route writes an approved `allow_task` row, decided by the person, for the card's site. `leaveFor` reads it as it reads their answer to an `allow_task` card, and `approval.Decide` is unchanged.

**Only a card the turn marked offers it.** `leave_site` is set when the card is asked, for a call whose reason is the signed-in site and that is not grave. The route refuses any other card with 409. A click that pays, buys, books, sends, posts, deletes or cancels, typing of personal data and a call that could not be read have no third answer and are not covered by one.

**A chat's leaves are read together,** each for its own time: `leaveFor` takes every answer still fresh, where it took the newest alone. A second site in an errand does not end the first.

## Why

- It is the person's own answer, on a card that names the site, in the chat. That is what decision 0853 and the checks ask for; they hold the step until the person answers, and they still do: the first step on a site always asks.
- It does not depend on the model. The card that would have been the first of twelve is the one that offers it.
- One rule and one row. Nothing reads a leave but `Decide`, and everything a leave never covers stays as `verify` holds it.
- Reading the newest answer alone would make "For this task" on a second site take the first site's leave away, in the middle of an errand that uses both.

## What it costs

- **A page the agent read can lead it to a plain step on that site with no card,** for as long as the leave lasts. The same is true of `allow_task`. Grave steps still ask, and the time is short and a setting.
- **"Plain" is Keystone's reading of the button's words** (`agents.browser_ask_words`).
- **The record gains a row** for each such answer: an approved `allow_task` card in the turn, saying what was allowed. It stands for no call.
- **Three answers on a card,** on a phone's width.

## What was not chosen

- **A setting that drops the cards.** It is what the fixed-rule checks refuse.
- **Raising the `allow_task` card by itself** before the first click. Keystone would be guessing the sites of an errand it has not seen.
- **A leave for all signed-in sites.** One answer would then cover a site the card never named.
- **Reusing Approve with a tick box.** Two different answers deserve two buttons that say what they do.

This builds on decisions [1043](1043-one-answer-covers-a-task-and-only-the-persons-own-answer-gives-it.md) and [0853](0853-every-click-and-typing-on-a-signed-in-site-asks-under-every-policy.md), and changes neither rule.
