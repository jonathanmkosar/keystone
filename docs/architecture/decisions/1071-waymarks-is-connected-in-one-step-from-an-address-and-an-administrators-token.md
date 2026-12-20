# 1071. Waymarks is connected in one step from an address and an administrator's token

December 20, 2026 · decided in the knowledge lane, building P12-01, on the owner's question that day of how Keystone gets to a seamless integration with Waymarks

## The question

Until now a person's Waymarks became their knowledge store by hand: set `knowledge.waymarks_address`, set `knowledge.adapter`, make principals in Waymarks with its command line, issue a token for each and store each as a secret with `tenant secret set`. The one-step setup on Scheduled (decisions [1009](1009-an-administrators-waymarks-token-sets-the-wiki-jobs-up-once-and-is-not-kept.md), [1017](1017-one-step-connects-search-by-meaning-and-one-command-checks-it.md), [1018](1018-keystone-asks-waymarks-whether-it-knows-its-tokens-and-the-setup-replaces-a-refused-one.md)) made the tokens, and only for a person whose store was already Waymarks.

What does a person do to connect Waymarks, and in what order does Keystone do the rest?

## The decision

**On the Memory screen a person pastes the address of their Waymarks and one administrator's token, once. `POST /api/v1/knowledge/waymarks/connect` does the rest, in an order where a failure leaves a person who was on another store with that store.**

1. **Nothing is saved until an administrator answers.** The token and the address are checked for shape, then Waymarks is asked who the token is at that address. A token that is not an administrator's (409 `not_admin`), an address that does not answer or is not a Waymarks (502 `waymarks`) and a malformed one (400) each end the call with nothing changed.
2. **The address is saved** as the person's `knowledge.waymarks_address`.
3. **The store's own agents are made**, as the setup makes them: `keystone-reader` (`*:read,search`), `keystone-intake` (`*:add_sources`), and `keystone-embedder` (`*:read,write_pages`) only when the person has an embedding model set, with Waymarks' two search settings put to that model. Each token goes to the person's vault. With `jobs: true` the four wiki jobs' agents are made in the same call.
4. **The store is read under the new reader**: Keystone opens the Waymarks store as a chat would and reads the catalog.
5. **Only then is `knowledge.adapter` set to `waymarks`.** If the reader was not answered the old store stays, and the reply says so (`switched: false`, with the problem).

The pasted token is used for the calls of that request and is in no setting, secret, log line, audit entry or reply. Connecting again is safe: a token Waymarks still knows is left, a refused one is replaced.

The reply says what was made, how many pages the store answered with, and whether the store was switched. The built-in store is not touched; what it holds is sent across by a second, separate step (decision [1072](1072-the-built-in-store-crosses-to-waymarks-as-sources.md)).

## Why

- **One paste is the least a person can do.** Keystone cannot make principals without an administrator, and cannot find a Waymarks without its address.
- **The adapter last.** A person whose store is switched to a Waymarks that does not answer has a Keystone that remembers nothing. Switching after the reader has read is the difference between a failed connect and a broken memory.
- **The same code as the setup.** The setup's part that makes roles and jobs became `setUpWith`, called by both, so the grants cannot drift apart.
- **Jobs by choice.** The wiki jobs spend model tokens on a schedule. A person connecting a store has not asked for that; the box is theirs to tick.
- **Least grants.** The reader cannot write and the intake cannot read, so the token recall uses cannot change the wiki, and a revoke stops one thing.

## What was set aside

- **Keeping the administrator's token** to mend things later. It can make and remove every principal; nothing Keystone does day to day needs that.
- **Switching the adapter first and switching back on failure.** Two writes where a crash between them leaves the wrong store.
- **Sending the built-in store's pages in the same call.** It can take minutes and can partly fail; a person should see the store connected first, then choose to send.

## What follows

- The hand steps in `docs/runbooks/wiki-jobs.md` still work and are no longer needed.
- A person already on one Waymarks who connects another has the new address saved at step 2. If a later step fails, their store is the new address with a token missing, and connecting again puts it right.
- An administrator's token is typed into a password field of Keystone's own page and sent to Keystone's own server, which is the person's own machine or their install.
