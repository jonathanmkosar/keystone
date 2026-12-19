# 1049. A browser for the agent comes from a connector

December 19, 2026 · asked for by the owner

## The question

A person may want their agent to open pages, click and type. Does Keystone drive a browser itself, or does the browser come from outside it?

## The decision

**Keystone ships no browser of its own.** A browser for the agent, when a person wants one, is an MCP server added as a connector, in Settings, Connectors ([connectors.md](../connectors.md)).

**Its tools run through the tool loop's one path, like any connector's.** Each call is recorded before and after in the audit log, timed under `agents.tool_timeout`, and checked by the approval rule. Its results are outside content unless the person says otherwise.

## Why

- The owner's word on December 19, 2026: driving a browser does not belong in the harness.
- A connector is already how a tool that is not Keystone's own reaches the agent. One path means one approval rule, one record and one set of checks, whatever the tool does.
- A person picks the server that suits them and changes it with no release of Keystone.

## What it costs

- A person who wants a browser sets one up: an MCP server found, run and added.
- Keystone knows such a tool by its name and by the server's own flag for a tool that only reads, never by what a call does on a page. A tool without that flag changes something and asks by default.
