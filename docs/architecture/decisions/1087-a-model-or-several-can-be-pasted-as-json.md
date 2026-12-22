# 1087. A model, or several, can be pasted as JSON

December 21, 2026 · interface lane, P11-01

## The question

Adding a model on the Models and keys page meant filling thirteen fields by hand, one model at a time. The owner, adding three on a phone, said: "We should update ui to accept a large object like json."

## The decision

- **Paste JSON**, beside Add a model, opens one box. It takes an entry as the setup files write it ([models.md](../models.md)), a list of them, `{"models": [...]}`, or several one after another. The marks of a code block and the curly quotes a phone types are taken too.
- **It says what it found before anything is sent**: each model by its label, and which of them is already here and would be replaced. The button says how many it adds.
- **Each model goes through the route the form uses**, one at a time, so the registry's checks and the audit log are the same and no route is new. A `ca_cert` path is refused as before (decision 0490).
- **One that is refused stays in the box with the registry's reason**, and the others are kept. Nothing is undone.
- **It takes what the form does not show**, such as the prices of cached text.
- **What cannot be read is said without repeating the text**, in case a key was pasted. A key is still stored by the form above the models, and never here.

## Why not another way

- **A route that takes a list.** It would need its own answer for a list that is half good. The browser sends a handful of models one by one as well.
- **Keeping all or nothing.** A person with two good entries and one slip would have to paste all three again.

## What it costs

A text with the same name twice is refused whole, since which one was meant is not known.
