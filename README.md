<p align="center">
  <img src="design/readme/keystone-loop.svg" alt="Keystone: a ring of six steps (watch, orient, decide, gate, act, learn) around the Keystone mark" width="800">
</p>

# Keystone

**An assistant of your own, on your own machines.**

Keystone is a private workspace for an AI assistant that works for one person: you. It runs on your computer, uses any model you choose, keeps your data in your own files, and shows every step of the work it does.

## What it does

- **Shows its work.** Every model call and every tool call is recorded, and you can read it.
- **Acts for you, inside limits.** It can browse, read your mail and calendar, research and run tasks in the background. Code checks every action before it happens, not a model.
- **Keeps your secrets.** Passwords live in a vault. No model ever sees one.
- **Uses any model.** Local or hosted. Sensitive content can be kept to a model on your own machine.
- **Serves a household.** Each person has their own data, and nothing crosses.

## Get started

You need [Go](https://go.dev/dl/) 1.26 or later.

    git clone <this repo's address>
    cd keystone
    go run ./tools/rebuild
    go run ./tools/tenant add "Your Name"
    go run ./tools/tenant password <the id it printed>
    bin/keystone serve

Open the address it prints and sign in. To talk to a real model, add one: [adding a model](docs/runbooks/adding-a-model.md).

## Status

Keystone is being built in the open. The workspace runs today. The part that watches and brings you what matters without being asked is next.

## Learn more

- [How it fits together](docs/architecture/overview.md)
- [The plan](docs/plan/PLAN.md) and [where the work stands](docs/plan/STATE.md)
- [Runbooks](docs/runbooks/README.md): back up, restore, add a person, add a model
- [Working on Keystone](CONTRIBUTING.md)
