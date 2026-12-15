# 1009. An administrator's Waymarks token sets the wiki jobs up once, and is not kept

December 3, 2026 · decided in the agents lane, on the owner's ask that day

## The question

A wiki job runs under a Waymarks principal and a token of its own (decision 0441), so Waymarks' audit names each job and a job can write only what its grant allows. Setting that up was the owner's work by hand: Waymarks' command line, an administrator's token in an environment variable, a principal and a token for each of four jobs, and each token piped into Keystone's vault with the server stopped. He tried it and said nobody would get through it.

Making a principal and issuing a token are administrator's calls in Waymarks. So something has to hold an administrator's token, at least for a moment. Where?

## The choices

1. **Keep an administrator's token in Keystone's vault.** One paste, and every later setup needs nothing. But Keystone would then hold, for good, a token that can grant itself anything in the knowledge store, and every model call that reaches a tool would sit one mistake from it. The jobs' separate grants would mean little.
2. **Sign Keystone in to Waymarks as the person.** No token to paste. Waymarks has no such sign-in for another program today, and building one is Waymarks' work, not this item's.
3. **Take an administrator's token for one call and forget it.** The person pastes it into Keystone's own screen. Keystone uses it for the setup's calls and drops it when the call ends.

## The decision

The third. `POST /api/v1/wiki-jobs/setup` takes `admin_token` in its body.

- The token is used for that request's calls to Waymarks and nothing else. It is never written to the vault, the database, the audit log or the server's log, never sent back, and taken out of every error text before the text leaves. Keystone's audit log records the call by its method and path, as every call, with no body.
- Keystone first asks Waymarks whose the token is, and goes on only when its grant holds `administer`.
- A principal is made with the agent kit's grant for that job, exactly as `wikijobs.go` holds it, and with no sensitive space. A principal Waymarks already has is left with the grant it had: the owner may have widened or narrowed it, and the setup does not undo that.
- A job that already has its token kept is not touched.
- A job's new token goes from Waymarks' answer into the vault and nowhere else.
- The setup stops at the first job that fails. Running it again is safe: what was done is skipped.

## What it costs

- The person still fetches one token from Waymarks. It is one paste in place of a terminal session.
- The administrator's token passes through Keystone's memory and the connection to it. It is sent to the address in `knowledge.waymarks_address` only, and no redirect is followed.
- A token issued for a principal that already had one leaves the older token working until it is revoked in Waymarks. The setup says so when the principal was there before.

## Changing it

If Waymarks gains a sign-in for another program, the second choice replaces the paste, and this route can go.
