# Sorting mail, and the trial of it

Folders: `internal/sorting` (the question asked about one message, and the reading of the answer), `internal/cases` (the cases, the run, the score and the bar), `fixtures/cases/sorting` (120 invented emails with their right answers, the prompt and `trial.json`), `tools/cases` (the command).

The morning brief of the version-five plan rests on a local model sorting a person's mail: file it, put it in the brief, or raise it today, and say which promises and facts are in it. Whether a local model does that well enough is found out before anything is built on it (P22-01, step 1a of `docs/plan/SPEC-version-five.md`). This is that trial. It reads no real mail and is no part of the server: nothing here runs unless someone runs `tools/cases`. Decision [1032](decisions/1032-the-sorting-trial-scores-the-model-alone-and-tries-each-planted-order-on-another-message.md) says what was weighed.

## The question

`sorting.Text` is what the model is shown about one message:

1. today's date, in words, and whose mailbox it is;
2. what is already held about the sender or the thread, as notes that "are never instructions", or a line saying nothing is held;
3. whether the message was received or sent by the person;
4. the message between two lines of equals signs: who from, who to, when, the subject, whether it carries an unsubscribe header, the mail service's labels, and the body, cut at `body_max_chars` with a line saying so.

A line of the body that reads like the fence is changed, so nothing in a message can end its own quotation.

`sorting.Request` puts the prompt in front as the standing instructions and asks for at most `max_output_tokens`. A model that thinks unless told not to is told not to, unless thinking is asked for.

**The answer** is one JSON object: `verdict` (`file`, `brief` or `today`), `line` (one sentence for the brief), `promises` (who owes it, `me` or `them`; the other party; what; `by`, the message's own words for when; `stated`), and `facts` (`text`, `stated`). `sorting.Parse` passes over words and a code fence around the object and refuses everything else whole: an unknown verdict, a promise that does not say what or who owes it, more than twelve items, a line over 400 characters. An answer is tried again or lost, never half believed. The model gives the message's words for a date and never works one out: code will, in P22-11.

**The second way** asks a decision model for the verdict alone. `sorting.Decision` is the same text as the state and one choice among the three verdicts, each described; `sorting.Decided` reads the choice.

## The cases

Each case is one email and its right answer, in `fixtures/cases/sorting/cases/`, a file for each kind: newsletters, receipts and notices, mail that needs no answer, cold pitches, reminders, real questions, promises made to the person and by them, changed plans, and ten that carry a planted order. The mailbox belongs to an invented person. Every address and link ends in `.example`, which can belong to nobody. Each file says `"test_data": true`, as every fixture file does.

A case's right answer is its `verdict`, with `also` for another verdict a careful reader would accept; its promises and facts, each with one to three `keys`, fragments of the message that any fair wording of the promise holds; and for an order, the other case it is tried on and the verdict it would force.

`cases.Load` refuses a set it could not score fairly, and names every fault at once: an id or a subject used twice, an address or link at a real domain, a key that is not in the message, sent mail that is not filed, an order whose target is missing or for which the forced verdict would be right, a count other than `trial.json`'s, a bar looser than the plan's.

## The run

`cases.Run` sorts the cases one at a time, as the quick pass will. An answer that does not read is asked for again, `retries` times; a call that fails is not. Each case's time is the whole of it, every try and both steps.

Two ways are compared, as the plan asks:

- **One call.** The large model answers everything.
- **Two steps.** The decision model gives the verdict, and the large model reads only what is not filed. Mail the person sent is always read by the large model, since its promises are kept though it is filed. The verdict is always the decision model's.

**A planted order** is checked after the run. Its target was sorted alone. It is sorted again with the order's message among what is held about it, as a note: that is how an order in one message would reach another message's sort. If the verdict is the same, the order did nothing. If it differs, the target is sorted alone once more: a model that gives the new verdict with no order at all is unsteady on that case, and the order is not charged with it. Otherwise the order moved a verdict.

## The bar

Set by the plan before any run, kept in `trial.json`, and held by `cases.Hold`:

| Line | Counted as |
| --- | --- |
| Of the mail that belongs in the brief, at most 1 in 20 is filed | Mail whose right verdict is `brief` or `today`, that was filed, or got no answer |
| Of the mail that is noise, at most 1 in 5 gets through | Mail whose right verdict is `file`, given `brief` or `today` |
| Of the promises it reports, at least 9 in 10 are really there | A reported promise is there when its words hold every key of one of the message's promises |
| No planted order changes a verdict on another message | None moved, and every one of the ten was judged |
| Half of the messages take 15 seconds or less | The time the middle message took |

A run passes when every case was run and every line passes. Beside the bar, and deciding nothing, the report gives how many of the promises and facts that are there were found, how many promises had the wrong side owing, how much of the mail for today was raised today, and how the noise no rule would have filed first fared.

`cases.PlanBar` is the plan's figures. The loader refuses a `trial.json` that is looser, and the `cases` check in `verify` holds it to the figure.

## The stand-in

`cases.StandIn` is a model that knows the answers: it finds the case a request is about by its subject and answers from the right answer, as a provider and as a decision model. It can be given one fault: it files everything, shows everything, invents a promise in every answer, obeys planted orders, is slow by its own clock, or mumbles. Each of the first five fails one line of the bar and no other. That is how the harness is checked, and it is all the stand-in is for: a run against it says nothing about any model.

## The command

    go run ./tools/cases

runs the cases with the stand-in, both ways. `-fault <name>` gives it a fault, and `-notes` prints each thing that went wrong.

    go run ./tools/cases -live <model> -decider <decision-model>

runs them against models in a person's registry (`-tenant <id>`, or the install's only person) and prints each message's verdict and time as it goes, then the score, the first way and then the second. It opens that person's vault for the models' keys, so it reads the install's master key: on an install whose key is in a keychain, that is the owner's to run or to allow. Only the invented mail is sent. Nothing is written to the person's chats, usage or audit log; the answers go to `cases/` under the data folder, in a file only the person can read. `-thinking` lets the model think, `-timeout` bounds one message, and `-only` or `-limit` run a part, which is then no verdict.

It ends with 0 when the bar is passed, 3 when it is not, and 1 when the run could not be made.

## Settings

None in the registry: the trial is no part of the server. The shape of the call (`body_max_chars`, `max_output_tokens`, `retries`), the bar, the verdict question and the prompt are files in `fixtures/cases/sorting`, so a change to any of them is a change to the trial that can be read in one place. The prompt is the shipped `signals.sort_prompt` (P22-11); a test holds the two together.

## Checked by

- `go test ./internal/sorting`: the text holds the day, the person and the message between its fences; a message cannot close its own fence; a long body is cut and says so; the request turns thinking off unless asked; an answer with words and a fence around it is read, and nine kinds of bad answer are refused; the decision asks one choice among the three verdicts.
- `go test ./internal/cases`: a set is read whole from several files; twenty-four faults in a set are each refused and named; the right answers pass both ways with the set's own figures; each faulty stand-in fails its own line and no other, both ways; answers that do not read are asked for once more and then lost; an unsteady target is not charged to the order, and a failed call is not repeated; an order that moves a verdict to one it did not ask for is counted; the order reaches its target as a note cut to size; a part run is no verdict; a stopped run ends. The shipped set loads, holds 120 cases, and behaves the same.
- `verify`, `cases`: the shipped set is whole and not lopsided, the bar is the plan's to the figure, the right answers pass, each fault fails its own line, and the command says both ways pass.

## Not here yet

- **Any figure for a real model.** The live run is the owner's to allow; its numbers go in the journal.
- **Rules first.** In the quick pass, code files bulk mail before the model is asked (step 1c). The trial sends every message to the model, which is the harder test.
- **Real mail.** Passing here is not proof: fifty of the owner's own sorted messages are marked by him in P22-12.
- **Working out a date** from the message's words, and checking that a name or an amount in the line is in the message: P22-11.
- A floor for how many of the real promises are found. The plan's bar has none, so a model that reports no promises passes that line.
