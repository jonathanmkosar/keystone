# 1089. A screen says one short line, and an i holds the rest

December 21, 2026 · interface lane, P11-01

## The question

A connector's tools were listed with their whole descriptions, which are written for the model: arguments, formats, "call it first". The Approvals screen did it for every tool, and most settings pages opened with a paragraph. The owner: "instead of having like large data dumps for these tools and explaining them in the UI ... we have hints or icons of like info", with "a sentence, not paragraphs" in what it opens, and "nowhere in the UI should ever be like that".

## The decision

- **A screen says one short line.** What someone may want besides is behind an i, in a small dialog of a few short points (`web/app/src/Info.tsx`).
- **A tool's description is never put on a screen whole**, not even in the dialog. It stays what the model reads.
- **Keystone's own tools have words for a person**: a plain name and one line, in `internal/turn/toolwords.go`, given by `GET /api/v1/tools` as `title` and `summary`, so the web app and the phone say the same. A test fails when one has none.
- **A connector's tool** has only what its maker wrote, so its first sentence is cut to a line for its row and to a sentence or two for the dialog (`briefWords.ts`).
- **It is held by a test.** `briefWords.test.ts` reads every screen and fails on a fixed explanation longer than 140 letters, and on a description printed whole.

## Why not another way

- **A summary written by a model** for each connector's tool. It would cost a call for each, could be wrong about what a tool does, and would put a stranger's text through a model to be shown as Keystone's words.
- **A hint on hover.** There is no hover on a phone.

## What it costs

What still asks after Always is now one tap away instead of on the page, on the screen where Always is set. The line on a tool that reaches other people stays in sight, and Allow all still says it before it is confirmed.
