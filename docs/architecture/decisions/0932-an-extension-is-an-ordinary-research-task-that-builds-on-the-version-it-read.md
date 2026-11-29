# 0932. An extension is an ordinary research task that builds on the version it read

November 29, 2026 · decided in P8-09

## The question

A follow-up sorted as `extend` starts "a small research pass of at most `research.extend_parts` parts, under `research.extend_budget_usd`, shown on the card like any start". What is that pass, and what does it build on?

## The decision

- **An ordinary research task made for the card** (decision 0801), with five columns of its own: `extends` (the task whose report it builds on), `extend_artifact_id`, `extend_version`, `extend_title` and `extend_base`, the text of the version it read when it started. Its most parts are `research.extend_parts` (2) instead of `agents.research_parts`, so Edit plan holds to them too; its budget is `research.extend_budget_usd` ($1, the person's own); everything else, the plan made first, the answers, the budget's split, the pause switch, a restart, the local slots, is research mode's.
- **Its steps are told what they are:** the plan step `research.extend_plan_prompt` with the report and the follow-up; each part the part brief with the follow-up and the question the report answered; the report step `research.extend_report_prompt` with the follow-up, the report, the findings and the sources (decision 0933).
- **It builds on the version it read.** The plan, the report step and the new version all use the stored text, so they agree with each other however long the task takes.
- The five columns are read by a query of their own, beside the task's row, so the row's scan is the same for every task and P8-08's changes to it do not meet these.

## Why

- Everything a research task promises (its budget shown first, nothing started without an answer, every call a turn's and recorded, the fixed rules) holds with nothing new.
- A copy of the text is small next to a report's limit, and is what makes the numbering certain: the sources the report step is given are the ones the new version lists.

## What it costs

- An edit the person makes to the report while the task works is not in the new version, which builds on the version the task read. The edit stays in the artifact's versions, and "About this report" names the version built on.
