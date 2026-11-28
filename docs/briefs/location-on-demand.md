# Brief: location when the agent needs it

Type: change (replaces the per-message choice of P10-06)
Requester: the owner
Owner: the owner
Status: clear (three answers assumed)
Last updated: November 28, 2026

## The ask

"Also for gps I don't want opt in every chat when agent needs it it should use it we should ask for account approval."

## The problem

Today a person taps "Use my location" for each message they want the position to go with (P10-06, the owner's earlier choice of "per message"). The owner now wants the agent to get the position itself when it needs it, after one approval for the account.

## Done looks like

- The first time an agent needs the position, the person is asked once: allow for my account, allow this time, or don't allow.
- Once allowed for the account, the agent gets the position whenever it needs it, with no tap and no question.
- The person can change the answer at any time in Settings.
- Work with no page open, such as a scheduled run, uses the last position Keystone knew, if it is recent, or the person's home place.

## Out of scope

- Following the person's position in the background. A position is read only when a tool asks for it.
- A position more exact than the person's `location.decimals`.

## Constraints

- The browser only gives a position to an open page, and asks its own permission the first time (decision 0602).
- The position is rounded before it leaves the page and again by the server (decision 0600).
- Every read of the position is a recorded tool call.

## Decisions

| Decision | Why | Hard to reverse? | Owner |
|---|---|---|---|
| Settled. The agent reads the position through a tool when it needs it, under one approval for the account (the owner, November 28, 2026) | No tap in every chat; the person still decides once | No | the owner |
| Assumed. A new person starts on "ask": the first read shows the approval card, whose "Allow for my account" sets the tool to always | Asked once, never again unless they change it | No | the owner |
| Assumed. With no page open, the last position is used if it is younger than `location.keep_for` (6 hours), then `weather.home`, then none | Scheduled work still knows roughly where the person is | No | the owner |
| Assumed. The composer's per-message control is hidden by default (`location.composer_control` off) | The tool replaces it | No | the owner |

## Log

- November 28, 2026: written from the owner's message. Read decisions 0600 to 0603 and the approval policy before writing.
