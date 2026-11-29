# 0783. The admin's connector routes are /api/v1/admin/default-connectors, and a change for one person is in their log

November 28, 2026 · decided in P7-10

## The question

The `admin isolation` check refuses an admin route with a path part named `connectors`, because no admin route may serve a person's connectors (P15-01). The admin's own connectors need routes. And when the admin gives one person a connector, or takes it away, should the person see it?

## The decision

- **`/api/v1/admin/default-connectors`**: list, add a remote connector (a command is 403 `command_line_only`, decision 0310), change, remove, and `/{name}/check`. The word check is unchanged: it still keeps a person's connector routes out of the admin's reach, and this path names the item, "Default connectors".
- **A change to a connector for one person** (added, changed, removed, or moved to or from them) is written in that person's own audit log before it is made and after, through `adminview`, with the key `connector <name>` and what changed (never a token or an address), as a change of their settings is (decision 0714). A general connector's change is in the admin's log alone, through the door.
- **Switching a general connector off for one person** is their `tenant-admin` setting `connectors.general_off`, on the existing person-settings route, already in both logs.
- A token is written in a body and never returned; a change may replace it (`token`) or take it away (`clear_token`).

## Why

- A person sees in Settings → Admin access that the admin gave them something, as they see a setting changed for them (A2: they see what the admin does with their numbers and settings).
- No new route for `general_off`: it is a setting, and the settings route already logs it on both sides.

## What it costs

- A path that differs from the person's `/api/v1/connectors`, explained here.