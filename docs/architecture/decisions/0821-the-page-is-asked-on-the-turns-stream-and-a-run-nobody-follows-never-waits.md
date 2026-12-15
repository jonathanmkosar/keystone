# 0821. The page is asked on the turn's stream, answers by a route, and a run nobody follows never waits

November 28, 2026 · decided in P10-08

## The question

The browser gives a position only to an open page (decision 0602). A tool runs on the server, inside a turn. How does the tool reach the page, how does the page answer, how does the tool know there is a page at all, and what keeps unattended work from waiting for one?

## The decision

- **The request is an event on the turn's stream**, `location_request`, written to `turn_events` like every event, so any page that reads the turn gets it, a page that joins late included. It is sent `pending` and again when the tool is done (`answered`, `refused`, `timed_out`, `stopped`), as the approval event is. It never holds a position.
- **The answer is a route**, `POST /chats/{id}/turns/{turn}/location`, with the request's id: the position, already rounded by the page and rounded again by the server, or the browser's problem in words. The waiting call is handed it in memory; a request no call waits for is 409 `not_waiting`.
- **A page is open when a stream of the turn is being read.** `Runner.stream` counts its readers for the turn; with none, the tool does not send a request and answers from the fallbacks at once. A scheduled run, a background task and a sub-agent are read by nobody, so they never wait. A person who opens such a run's chat while it works is following it, and their page is asked like any other.
- **The tool reaches its turn through its context**: `runPlanned` gives each call's context the turn (`Runner.withLocating`), so the tool lives in the server's registry, is listed with every tool, and needs no binding to the runner; outside a turn it answers from the fallbacks alone.
- **The wait** is `location.timeout` (10s), cut to the call's own time limit less half a second so the fallbacks still answer; the browser is given a second less than the server, so its "took too long" still arrives. An answer that comes as the wait ends is still taken.
- **A replayed stream never asks the browser.** The page waits 300 ms after a pending request and asks only if no later event settled it, it has not taken it, and it is not long past its wait (a minute's slack for a phone's clock).

## Why

- The stream is already the one channel from a turn to its page, resumable and kept; a second channel (a socket, a poll of its own) would be a second thing to keep open on a phone.
- Counting readers is the only fact the server has that a page is there. A turn's actor does not tell: background tasks and sub-agents run as the person.
- Keeping the waits in memory loses nothing a restart needs: a turn that was running when the server stopped is closed or resumed, and a resumed call asks again.

## What it costs

- A page that reads the stream but cannot answer, such as a phone that locked its screen, holds the call for the whole wait, ten seconds as shipped, before the fallbacks.
- Two pages of the person's that follow the turn are both asked; the first answer is taken and the second gets 409. Each asked its browser once.
- A stream replayed while its request truly waits is answered after 300 ms rather than at once.
