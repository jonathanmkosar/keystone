# Skills

Folder: `internal/skills`. The turn's side is `internal/turn/skills.go`. Decision [1096](decisions/1096-a-skill-is-words-the-person-approves.md).

How a person wants a kind of work done: a name, a line that says when it is used, and instructions. Rows of the person's own database: `skills`, `skill_versions` (the words before each change, twenty back) and `skill_loads` (each time a turn loaded one, with its words as they were).

## In a turn

1. With a skill on, a call that offers tools has a paragraph in its standing instructions: `agents.skills_text`, and under it each skill's name and line, by name. It offers `load_skill`. With none on there is neither.
2. `load_skill` only reads, so it does not ask. Its result is the person's own words and not outside content. The load is a row of `skill_loads`, which the inspector shows for the turn.
3. A later step's review is given the newest five skills the chat loaded, beside what the person said.
4. `save_skill` keeps a new skill, or changes the one of that name. It asks each time (`asksEveryTime`), and is not offered in a turn no person sent, nor to a model with a window under `agents.skill_tools_min_window`: the words of every tool are in every call, and with them a model of 8,192 tokens had no room left to answer.

## Routes

| Route | What |
| --- | --- |
| `GET /api/v1/skills` | The skills, by name, and the limits. |
| `POST /api/v1/skills` | A new one: `name`, `when` and `instructions`, or a SKILL.md as `markdown`. |
| `PATCH /api/v1/skills/{skill}` | New words, or `on`. |
| `POST /api/v1/skills/{skill}/back` | The words before the last change. |
| `DELETE /api/v1/skills/{skill}` | Removes it. |

## Settings

`agents.skills_text`, `agents.skills_most` (100), `agents.skill_name_max_chars` (60), `agents.skill_when_max_chars` (500), `agents.skill_instructions_max_chars` (40000), `agents.skill_tools_min_window` (16000).

## The screen

Settings, Tools and research, Skills (`web/app/src/SkillSettings.tsx`). Each has a switch, Edit, Put back when it has an earlier version, and Remove. It is provisional: there is no mockup.
