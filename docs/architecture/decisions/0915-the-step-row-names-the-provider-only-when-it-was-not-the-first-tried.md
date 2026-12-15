# 0915. The step row names the provider only when it was not the first tried

November 29, 2026 · decided in P7-08

## The question

"A step row says which provider answered when it was not the first tried" (`SPEC-web-search.md`). Where does the screen learn it, and what does the row say?

## The decision

The screen reads the result's last line, which the web tools already write and the audit log already keeps (decision 0684): `Answered by <name>.` or `Answered by <name>, after <name> (<why>), ...`. `searchWords.ts` parses it with the same pattern as `web.Answered`. When providers were passed over, the row's right side adds, after the count of results: "from brave, after tavily (out of quota)". When the first provider tried answered, the row says nothing more.

## Why

- No new field in the turn's stream or record: the line is there for every search since P7-06.
- Naming the provider on every row would be noise; the spec asks for it only when the fallback moved.

## What it costs

- The screen depends on the line's words. The pattern is in one function on each side, each with tests: the web package's tests read every search's line with `web.Answered`, and `searchWords.test.ts` reads the same lines in the web app.
