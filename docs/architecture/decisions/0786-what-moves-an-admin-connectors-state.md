# 0786. What moves an admin connector's state

November 28, 2026 · decided in P7-10

## The question

P7-06 reads each search provider's documented answers into its states. An MCP server documents none: what does each answer mean for an admin connector?

## The decision

| Answer | Means |
| --- | --- |
| A result, including a tool that failed on its own terms (`isError`) | Answered: ready. |
| HTTP 401 or 403 (`mcp.ErrRefused`) | Refused, until the token in the install vault changes. |
| HTTP 429 (`mcp.RateLimited`, new in `internal/mcp/ratelimit.go`), with its `Retry-After` in seconds or as a date | Rate limited: cooling for the wait, `connectors.cooling_for` with none, out when the wait is `connectors.cooling_max` or more. |
| Unreachable, timed out, another status, a broken answer | Unavailable: failing after `connectors.fail_after` in a row. |
| The call stopped by the person or the turn | Neutral: nothing changes. |
| Its token missing from the vault, or its address no longer allowed | Not called, and nothing changes: the admin's setting is wrong, not the server. |

The admin's **check now** (`POST /api/v1/admin/default-connectors/{name}/check`, and `tools/admin connector check`) lists the server's tools: a forced soft test that costs no call, which brings a failing or refused connector back when it answers. A call's error keeps what it came from under its redacted words (`redactedError` in `pool.go`), so the kind can be told while only the words are ever shown.

## Why

- A tool's own failure is the tool's answer, not the server's trouble: counting it as a failure would take a working server out.
- Listing tools is the one call every MCP server answers that does no work, so it is the free check P7-06's soft tests prefer.

## What it costs

- A server that answers a spent quota as a tool error, with no status, is never seen as out; Keystone's own limits still bound it.