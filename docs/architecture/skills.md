# Skills

Folder: `internal/skills`. The turn's side is `internal/turn/skills.go`. Decision [1096](decisions/1096-a-skill-is-words-the-person-approves.md).

How a person wants a kind of work done: a name, a line that says when it is used, and instructions. Rows of the person's own database: `skills`, `skill_versions` (the words before each change, twenty back), `skill_offers` (below) and `skill_loads` (each time a turn loaded one, with its words as they were). It may name the model its work is done on.

## In a turn

1. With a skill on, a call that offers tools has a paragraph in its standing instructions: `agents.skills_text`, and under it each skill's name and line, by name. It offers `load_skill`. With none on there is neither.
2. `load_skill` only reads, so it does not ask. Its result is the person's own words and not outside content. The load is a row of `skill_loads`, which the inspector shows for the turn.
3. A later step's review is given the newest five skills the chat loaded, beside what the person said.
4. `save_skill` keeps a new skill, or changes the one of that name. It asks each time (`asksEveryTime`), and is not offered in a turn no person sent, nor to a model with a window under `agents.skill_tools_min_window`: the words of every tool are in every call, and with them a model of 8,192 tokens had no room left to answer.

## Its own model

Decision [1098](decisions/1098-skills-are-a-place-of-the-menu-and-may-name-a-model.md), `internal/turn/skillmodel.go`. The person may name a preferred model for a skill (`model`, a registry name).

- From the step after a turn loads the skill, its calls go to that model. With several loaded, the newest that names one decides.
- When that model is gone, has no key, may not be picked under the admin's policy, cannot use tools, cannot see an image the chat holds, may not read what the chat holds (fixed rule 3), or fails before any of its reply is passed on, for any reason, the same step goes to the turn's own route: the chat's model, then `routing.fallback_models`. The turn stays there.
- The chat's model does not change. Each reply is recorded under the model that wrote it, and a failed call is in the audit log and the usage records like any other.
- Only the person sets it. `save_skill` cannot, and changing a skill's words keeps it.
- The test tenant is answered by its recorded turns, whatever a skill names.

## A job asked for again

Built in P26-03, decision [1128](decisions/1128-an-offered-skill-is-made-of-the-persons-own-words.md): `internal/skills/offers.go` (what is alike, what a model is asked, what is kept) and `internal/turn/skilloffers.go` (the round, and what a yes does). It runs beside the look at what went wrong, every `fixes.every`, while no reply is being written.

1. Each turn the person sent is looked at once, ten minutes after it ended. `Alike` finds the earlier ones that may be the same job, by their words and the tools they used, `agents.skill_offers_within` back. It is wide, and offers nothing by itself. Two requests in one chat count only when they are half a day apart.
2. With `agents.skill_offers_times` of them, a model that is local or trusted says which are one job, and writes the skill. It is given what the person typed and the names of the tools, and never what a tool returned or the assistant wrote.
3. The answer is held to the limits of a skill, to a name no skill has, and to one offer for a job, whatever was said to it.
4. It waits on the Skills page: Save skill, Change it first, No thanks. A line about it is on Operations and at the brief's foot. Only a yes makes a skill.

Not looked at: an incognito chat, a chat that holds sensitive content (a skill's words go to every model), a turn done by a skill, and one no person sent.

A later change to the skill asks as every `save_skill` does.

## Routes

| Route | What |
| --- | --- |
| `GET /api/v1/skills` | The skills, by name, those offered, and the limits. |
| `POST /api/v1/skills` | A new one: `name`, `when` and `instructions`, or a SKILL.md as `markdown`; and `model`. |
| `PATCH /api/v1/skills/{skill}` | New words, `model`, or `on`. |
| `POST /api/v1/skills/{skill}/back` | The words before the last change. |
| `DELETE /api/v1/skills/{skill}` | Removes it. |
| `POST /api/v1/skill-offers/{offer}/save` | Yes to an offered one, with words of it changed or not. 409 `answered` the second time. |
| `POST /api/v1/skill-offers/{offer}/decline` | No. |

## Settings

`agents.skills_text`, `agents.skills_most` (100), `agents.skill_name_max_chars` (60), `agents.skill_when_max_chars` (500), `agents.skill_instructions_max_chars` (40000), `agents.skill_tools_min_window` (16000), `agents.skill_offers` (on), `agents.skill_offers_times` (2), `agents.skill_offers_within` (60 days), `agents.skill_offers_prompt`.

## The screen

Skills, a place of the side menu (`web/app/src/SkillsPage.tsx`, `/skills`), with Hooks beside it and one search over both. The view is `skills` ([views.md](views.md)). Each has a switch, Edit, Put back when it has an earlier version, and Remove. It is provisional: there is no mockup.
