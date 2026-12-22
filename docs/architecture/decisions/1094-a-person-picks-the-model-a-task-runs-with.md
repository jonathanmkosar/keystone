# 1094. A person picks the model a task runs with

December 21, 2026 · agents lane, P8-01 and P8-03

## The question

The owner: "I should be able to select the model the scheduled task runs with." The schedule's form had the choice, under the clock and the zone, where he did not find it. The task he was looking at was not a schedule yet, and a background task had no choice at all.

## The decision

- **The choice of model stands right under the prompt** in the form for a scheduled task, on the web and the iPhone.
- **Edit on a background task has the same choice.** `POST /chats/{id}/tasks/{task}/again` takes `model`: a name in the registry, or empty for a new chat's own. Absent leaves it as the task had it, so Run again keeps a picked model.
- **A task says which model was picked for it** (`model`, the column `jobs.chosen_model`), apart from the model its rounds are sent with, so a task nobody picked for goes on following the person's default and Auto.
- **Make it scheduled carries the picked model along.**
- A model that is not in the registry, cannot be used, or answers no chat is refused with a 400.

## Why not another way

- **Letting `start_background_task` name one.** A model that starts work would then choose what it costs. The person picks.
