# 0933. The new version is the report and one new section, numbered after it

November 29, 2026 · decided in P8-09

## The question

"Its findings are written into the same report as a new version of the artifact, with a line under 'About this report' saying what changed and when. Sources stay numbered across versions." Does a model rewrite the report, and how are the sources numbered?

## The decision

- **A model writes one new section; Keystone writes the version.** The new version is the report's text up to its list of sources, as the version built on had it; the new section; `## Sources`, with the report's own lines exactly as they were and the new ones after; and `## About this report`, with its lines as they were, one more saying when it was extended, from which follow-up, by how many parts that read how many sources, which section was added to which version, and which new sources it cites, and then the pass's own notes (a part that did not finish, the budget, citations taken out).
- **Numbers across versions.** The sources the parts read are numbered after the report's highest number, of a source or of a citation in its text; a page the report already cites keeps its number. The report step is given that list. In its section, a report's source keeps its number; a new source cited gets the next number in the order the section first cites it, so the list stays without gaps; a number that names neither is taken out and counted.
- A section with no heading of its own, or one Keystone put together at the budget, goes under the task's title, its own headings a level down.

## Why

- A rewrite by a model could change what the report said and how it was cited; one section added cannot. The person sees exactly what changed by comparing the versions.
- A source keeps its number for the life of the report, so a citation in the old text never changes meaning.

## What it costs

- A report only grows. A follow-up that corrects an earlier section adds a section that says so; it does not change the old one.
- A report whose list of sources was edited away is read as text with no sources: new sources are numbered after the highest citation in it.
