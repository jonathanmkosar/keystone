# 1054. A tool of a view that is off is not offered, not asked about, and refused in the registry

December 20, 2026 · decided in P15-04 · provisional on answer A3, assumed · touches the agents lane's `internal/tools` and the chats lane's `internal/turn`

## The question

A view's tools must be off with it: a person without Artifacts should not have `create_artifact`, one without the connectors view no connector's tool. Tools reach a turn from three places (the server's registry, the knowledge lookups, the person's connectors), and the approval rule and the step review sit between a model's call and its run.

## The decision

**`tools.Call` gains `Withheld`, a reason. `Registry.run` refuses a call that carries one before it looks the tool up.** The turn sets it from `turn.Options.Withheld`, which `internal/app` gives it from `views.Gate`.

- **Not offered.** The turn takes withheld tools out of what a step's model call is sent.
- **Not asked about.** A call of a withheld tool gets no approval card. The person could not use the tool by answering it.
- **Refused where every tool runs.** The server's tools, the lookups and the connector tools all run through a `tools.Registry`, so one check covers the three. The refusal is recorded as any refused call is, and tells the model the tool is not part of this person's Keystone.
- **By name or by kind.** Artifact and agent tools are named. Every lookup is the memory view's and every connector tool the connectors view's, since their names are the person's own.

## Why

- **The registry is the one place a tool runs**, and it already refuses. A check only in the offer would leave a model that remembers a tool's name from earlier in the chat.
- **Nothing of fixed rule 2 changes.** `internal/tools/approval`, the step review and `Registry.run`'s approval checks are as they were. A withheld call is refused before any of them and can never run, so the change can only make a tool run less. `internal/tools` still imports no setting: it is handed a string.
- **Small in `internal/tools`**, as the item asked: one field and one refusal.

## What it costs

- **Three lanes' files are touched**: `internal/tools/tools.go`, four files of `internal/turn`, and `internal/app`.
- **The views are read once for each step of a turn** for a person not on `full`.
- **A chat's history may name a tool the person no longer has.** The model is told once, in the refusal, and may still try again.
