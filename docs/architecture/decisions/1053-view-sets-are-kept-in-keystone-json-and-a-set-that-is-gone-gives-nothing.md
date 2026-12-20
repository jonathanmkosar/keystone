# 1053. View sets are kept in keystone.json, full is worked out, and a set that is gone gives nothing

December 20, 2026 · decided in P15-04 · provisional on answers A4 and A5, assumed: named sets with additions and removals for one person, and `simple` as chats, projects, artifacts and general settings · builds on decision [0710](0710-install-values-are-kept-in-keystone-json.md)

## The question

Where the sets live, what a person with no set has, and what a person has when their set is removed.

## The decision

- **A set is a name and a list of view ids**, kept for the install in `keystone.json` as `view_sets`, beside the people and the install's settings, read from disk at each read and written without touching what it does not know.
- **Only what the admin changed is stored.** `full` is never stored: it is every view in the list, so a view a later item adds is in it, and it cannot be changed. `simple` ships in code and is stored only once the admin changes it; removing the stored one puts it back as shipped.
- **Three `tenant-admin` settings say what one person has**: `views.set` (ships as `full`), `views.add`, `views.remove`. A removal wins over an addition. The admin sets them through the route P15-03 built, so each change is in both audit logs with no new code.
- **Two `tenant` settings are the person's own**: `views.hidden` and `views.order`. They are cut down to views the person has when read, so neither can give one.
- **A set that is gone gives nothing.** A person whose set no longer exists has the always-on views and their own additions. The admin's screen says so.

## Why

- **`keystone.json`** already holds what is true of the whole install and is not a setting with one value (the people, the install's values). A set is a list an admin edits, not a registry key.
- **`full` as the shipped default** is what "nothing changes until an admin chooses" needs. Existing people have no stored value and so are on it.
- **Failing closed for a removed set**: the other choice, falling back to `full`, would make removing a set the way to give a restricted person everything. Chats and Settings stay, so the person can still sign in, work and ask.
- **Settings for the person's part** keep it under the code that already checks who may set what: a person's own route refuses a `tenant-admin` key.

## What it costs

- **Removing a set that people are on shrinks them to chats and settings** until the admin picks another. The screen warns; nothing stops it.
- **The additions and removals are text with commas**, checked when the admin sets them. A view that is later taken out of the list is passed over when read.
- **A set's change reaches a person at their next call**, with no restart; there is no notice to the person.
