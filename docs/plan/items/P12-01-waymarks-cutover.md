# P12-01. Waymarks cutover

Status: provisional
Lane: knowledge
Depends on: P6-06, P8-06
Owner gate: Tokens for the owner's real Waymarks, and his go-ahead to switch off New Keystone's wiki writes.
Built without the gate: The adapter and jobs are proven on a Waymarks test tenant.
Scope: Keystone's own Waymarks tokens for the owner's real instance; New Keystone's save_to_wiki switched off when the memory pass is live.
Proof: Waymarks' audit shows only Keystone's role tokens writing for the owner.

See `docs/plan/PLAN.md` for the design this item delivers, and `docs/plan/PARALLEL.md` for lanes and gates.

## Plan and result


### Plan (December 20, 2026)

The owner asked for this to be started, and asked how Keystone gets to a seamless integration with Waymarks. The gate stands: his tokens for his real Waymarks and his go-ahead to switch off the older Keystone's wiki writes. What is built without it, in this order, each step committed on its own:

1. **A real Waymarks test instance on this machine**, built from Waymarks' source outside this repo, with invented data and its tokens in a scratch folder only.
2. **The adapter proven on it.** The contract suite runs against a real instance by an opt-in the ordinary test run never takes (an environment variable naming the address and a file of tokens; unset, it skips). Each place the adapter misread Waymarks is fixed in the adapter and in the fake together, with a test. Then the one-step setup (decision 1009), one round of each wiki job, and Connect Waymarks again (decision 1018) after a revoke, all against the instance with the fake provider. Real relevance scores are recorded.
3. **Connecting is one step for a person.** On the Memory screen: the address and one administrator's token, once. Keystone makes the reader, the intake and the embedder with the least grant each needs, keeps each in the vault, keeps nothing of the pasted token, checks the store answers and sets `knowledge.adapter` to `waymarks`. Contract first, then the server, then the screen.
4. **A way across from the built-in store.** A person who started on the built-in store sends its pages to Waymarks as sources through the intake token, with a count of what went and what did not, and no silent overwrite.
5. **The cutover, ready for the owner.** A runbook, `docs/runbooks/waymarks-cutover.md`, and the item's proof as a command: it reads Waymarks' own audit record and says which principals wrote, so "only Keystone's role tokens wrote" is shown.

Then the write-up: `knowledge-waymarks.md` with "Not proven yet" brought up to date, decisions from 1070, journal knowledge 021, and this item `provisional` on the owner's tokens and go-ahead.

Left for the owner, whatever is built: pasting his administrator's token, switching off the older Keystone's wiki writes, and running the proof on his own Waymarks.

### Result (December 20, 2026)

Provisional on the owner: his administrator's token for his real Waymarks, and his word to switch off the older Keystone's wiki writes. Everything that does not need those is built and was proven on a real Waymarks test instance on this machine.

- **The adapter on a real Waymarks.** The contract suite and the adapter's own tests pass there with all three tokens, with two and with the reader alone. The adapter had misread nothing; two of the fakes had, over which names a space may have and whether a first source makes its space, and both are put right. The one-step setup, a round of each of the four jobs, and a revoked token replaced all pass there too (decision 1070).
- **Connecting is one step**, on the Memory screen: the address and an administrator's token, once (decision 1071).
- **The way across** from the built-in store: pages and kept notes go as sources, counted, not twice, a sensitive page only to a sensitive space, and nothing removed (decision 1072).
- **The proof as a command**: `tenant waymarks writers` reads Waymarks' own audit log and names who wrote (decision 1073). On the test instance it said yes while only Keystone's agents wrote, and no, by name, once another agent had.
- **The relevance bar stays at 0**, on scores seen there (decision 1074).
- **The runbook**: `docs/runbooks/waymarks-cutover.md`.

Left for the owner: that runbook, from step 1 to step 6, on his own Waymarks. When step 6 says yes after a day of use, the item is done.
