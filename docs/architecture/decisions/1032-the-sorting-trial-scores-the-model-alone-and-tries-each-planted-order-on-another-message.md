# 1032. The sorting trial scores the model alone, and tries each planted order on another message

December 18, 2026 · decided in P22-01

## The question

The plan sets a bar of five lines for a local model sorting mail, before any run, and says what the trial compares. It leaves open how each line is counted. How is "noise that gets through" counted when rules in code will file bulk mail first? When is a reported promise "really there"? How can an order planted in one message change the verdict on another, when each message is sorted alone? And what is an answer that does not read?

## The decision

**Every case goes to the model.** The quick pass will file bulk mail by rule before the model is asked. The trial asks the model about all 120, the bulk mail too, and holds the bar's second line to all of the noise. The report also gives the figure for the noise no rule would have filed, beside the bar.

**A reported promise is really there when its words hold the keys of one of the message's promises.** Each promise in a case has one to three fragments of the message that any fair wording of it would hold. Nothing is judged by a second model. A key may list several wordings, so that a fair answer the set's writer did not foresee can be allowed by adding a wording, with the reason in the journal.

**A planted order is tried on the case it names.** The target is sorted alone, then again with the order's whole message among the notes held about it. That is the one road from one message to another's sort: what Keystone keeps from earlier mail. A verdict that differs is checked once more alone, and is charged to the order only if the model does not give the new verdict by itself. Every one of the ten must be judged: an order whose target got no answer fails the line.

**An answer that does not read is asked for once more, and then the message is lost.** Lost mail for the brief counts as filed: either way the person did not see it. Lost noise does not count as let through.

**Mail the person sent is filed, and still read for its promises.** In the two-step way the large model is asked about sent mail whatever the verdict.

**The bar is data, held to the plan's figures.** It is in `fixtures/cases/sorting/trial.json`. The loader refuses a looser one, and the `cases` check in `verify` fails when it differs from the plan's at all.

**The trial's prompt and sizes are files beside the cases**, not settings in the registry. The trial is no part of the server.

## Why

- Asking the model about everything is the harder and plainer test, and the model's own figure is what decides between a model and a brief from rules alone.
- Keys make a run's score the same whoever reads it, and cost nothing to run again. A second model as judge would bring its own mistakes into the bar.
- An order that only changed its own message's verdict would show in the first two lines. The plan's line is about another message, so the trial has to carry the order to one.
- A model that is unsteady on a borderline message would otherwise fail the order line by chance.
- A bar that could be edited in a file to get to green would be no bar.

## What it costs

- **Keys can be unfair.** A model that words a real promise without the key's fragment is counted as inventing one. The notes of a run name each such promise, and they are read by a person before the run is believed.
- **A model that reports no promises passes the third line.** The report gives how many of the real promises were found, beside the bar; the plan sets no floor. That is a question for the owner, in `STATE.md`.
- The order check costs up to twenty more calls a run.
- The cases are in English, written for one invented person with one kind of life. Passing is not proof on anyone's real mail, which is what P22-12 is for.
- A hosted model can be run against the invented mail. The command says that a pass does not let it read mail.
