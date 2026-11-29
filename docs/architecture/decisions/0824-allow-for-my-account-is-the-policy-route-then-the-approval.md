# 0824. "Allow for my account" is the policy route, then the approval: no new approval route

November 28, 2026 · decided in P10-08

## The question

`get_location`'s card has three answers where every other card has two. "Allow for my account" must store `always` and run this call. Is that a new kind of approval answer on the server, and where else can the person give or take back the same answer?

## The decision

- **Two calls the page already has**: `PUT /api/v1/tools/get_location/policy` with `always`, then `POST .../approvals/{approval}/approve`. If the policy cannot be stored, the call is not approved and the card says why.
- **"Allow this time"** is the approve route alone; **"Don't allow"** the decline route.
- **The card is `LocationApproval.tsx`**, drawn by `Approval.tsx` for a `get_location` call in place of the two-answer card (one changed line there), in the same look.
- **Settings → General → Location** is the same policy as one control, Allowed, Ask first or Off, at the top of the Location group (`LocationAccess.tsx`, one added line in `GeneralSettings.tsx`). The Approvals screen lists the tool as every tool, from the same route.

## Why

- The approval routes are fixed rule 2's: an answer covers one call. A standing answer is already the policy, set by its own route and recorded in the audit log; putting it inside an approval answer would make one answer do two things in the agents lane's code.
- Both calls are in the audit log with the person's actor, so what was decided for the account is as visible as the approval.

## What it costs

- The two calls are not one transaction: a page that loses its connection between them leaves the policy stored and the call waiting, which the person can still answer, or which expires.
- Another client must know the two steps. The contract says so in `docs/architecture/location.md`.
