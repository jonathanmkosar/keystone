# 1090. A task's steps are reviewed by what the task was asked, and a task can be run again, changed and deleted

December 21, 2026 · agents lane, P10-31 and P8-01

## The question

The owner had set every tool to Always, and his daily briefing went on asking: "I keep on having to approve everything still after we updated settings to always allow". Decision 1051 lets an Always tool run after outside content when Keystone's review ties the step to the person's words. It reviewed only a turn the person sent. A background task's rounds, a scheduled run's and a sub-agent's are sent by code, so none was ever reviewed: from the first page such a run read, every step of it asked, and a run with nobody there to answer stopped. And when he wrote in a task's chat himself, the review saw his last message and not the task, and said he had never mentioned the site the task was about.

He also could not do anything with the task: "there's really nothing to manage the schedule task to edit it or delete it or rerun it".

## The decision

**The review is told what the chat was asked to do** (`internal/turn/mandate.go`, `turn.Options.AskedFor`).

- **A background task's chat and a scheduled run's**: the task's words, what the person wrote in the chat it was started from until then, and what they wrote in the task's own chat.
- **A sub-agent's chat**: what the turn that started it was asked. Never the part's own words, which the parent's model wrote.
- **A task's words count only when the person stood behind them**: they wrote them; or a model did, and they answered that call's card, or the review cleared it, or it ran under their Always in a chat that had read nothing from outside. Words from a call that ran under Skip the review after outside content do not count, since what the chat read may have written them. The same holds for a schedule's prompt.
- **Research and the wiki jobs** are not reviewed, as before.

**The rule did not move.** `approval.Decide` is as it was: a cleared call runs only under the person's own Always; Ask asks; Never refuses; a call that reaches other people asks every time, and so does an address the agent wrote itself. The review still never sees anything the chat read.

**The review's instruction** says that looking things up, opening pages and moving about a site the work is on are part of the work, and that a click named only by a reference is too when the work is on a page. Buying, paying, sending, posting, signing up and deleting are not, unless they were asked for.

**What a person does with a task** that has ended, in its own chat: Run again, in a new chat; Edit, which runs it with new words; Make it scheduled, which opens the schedule form filled in; and Delete, with its chat. A scheduled run leads to its schedule. Two routes: `POST .../tasks/{task}/again` and `DELETE .../tasks/{task}`.

**A model can change a schedule** with `change_schedule`: edit, pause, resume, run now, delete. It asks unless the person set it to Always, as `create_schedule` does.

## What it costs

- A judge that sees `{"ref": "e41"}` cannot know what that click does. With the new instruction it will let more such clicks run than before, in a run nobody watches. A page that tricks the agent into the wrong click on the site it is working on is the risk taken for a run that can finish by itself. `agents.step_review` set to `ask` takes it back.
- Each such step of a run is one more small model call, inside the run's budget.
