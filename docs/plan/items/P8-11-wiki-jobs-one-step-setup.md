# P8-11. The Waymarks jobs are set up in one step

Status: provisional
Lane: agents
Depends on: P8-06
Owner gate: The owner's own administrator's token in Waymarks, pasted once on the Scheduled screen, for the live setup.
Built without the gate: Everything: the route, the box on the screen, the tests against the fake Waymarks.
Scope: The owner's ask of December 3, 2026, after setting the jobs up by hand took a terminal, an administrator's token in an environment variable, a principal and a token for each job, and a stopped server: "we need one stop shop. if someone set this up they would be frustrated and lost and give up". One box on the Scheduled screen takes an administrator's Waymarks token once. Keystone makes each job's principal in Waymarks with the agent kit's grant where there is none, issues it a token of its own, and keeps that token in the person's vault. The administrator's token is not kept.
Proof: `TestOneStepSetsTheWaymarksJobsUp` and `TestSetupWantsAnAdministratorsToken` in `internal/wikijobs`; the web build and tests; verify green; the box seen on the released server.

See `docs/plan/PLAN.md` for the intent and `docs/plan/PARALLEL.md` for lanes and gates. There is no mockup for the Wiki upkeep section (P1-05).

## Plan

Built on `reboot` by the integrator. Decision 1009, journal `docs/journal/2026-12-03-agents-033.md`.

1. `internal/wikijobs/setup.go`: `POST /api/v1/wiki-jobs/setup` with `admin_token`. It asks Waymarks whose the token is and wants `administer` in its grant. For each Waymarks job with no token kept: read its principal, make it with the kit's grant if Waymarks has none, issue it a token labelled `keystone`, keep the token under the job's secret, and put the job's schedule in step. A job that has its token is left alone. It stops at the first job that fails and says why.
2. `client.go`: `dial` makes a caller under any one token from the person's settings; a job's caller is built on it.
3. `WikiJobs.tsx`: a box above the jobs while any Waymarks job waits only on its token: what it does, where to get the token, a password field and one button, then what was done for each job.
4. Docs: `wiki-jobs.md`, the runbook, decision 1009, the journal, `STATE.md`.

## Not in it

- Signing a person in to Waymarks through Cloudflare Access is Waymarks' own (its settings `signin.*`), and is not set from Keystone.
- The reader, intake and embedder tokens of the knowledge store are still stored by hand (`docs/architecture/knowledge-waymarks.md`). The same step could make them; that is a follow-up.

## Result

Built, December 3, 2026. Journal `docs/journal/2026-12-03-agents-033.md`, decision 1009, "Setting the jobs up" in `docs/architecture/wiki-jobs.md`. Provisional on the owner's live setup with his own token.
