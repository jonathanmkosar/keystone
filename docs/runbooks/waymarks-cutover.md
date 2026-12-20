# Moving to Waymarks

For the owner. After this, Keystone keeps what it remembers in your own Waymarks, what it remembered before is there too, and nothing but Keystone's own agents writes there for you. Allow a quarter of an hour. Nothing here deletes anything, and the last section is the way back.

How it works: [knowledge-waymarks.md](../architecture/knowledge-waymarks.md) and [knowledge-crossing.md](../architecture/knowledge-crossing.md).

## Before you start

- Keystone is on a build that has **Connect Waymarks** on the Memory screen.
- Your Waymarks is running, and you can sign in to it as an administrator.
- Make a backup of each if you want one: [backup-and-restore.md](backup-and-restore.md) for Keystone, and Waymarks' own backup for Waymarks.

## 1. Switch off the older Keystone's wiki writes

Do this first, so the proof at the end starts from a clean moment.

1. In the older Keystone, switch off saving to the wiki (`save_to_wiki`), or stop the older Keystone.
2. In Waymarks, open Admin, People and agents, find the name it wrote under, and revoke its token. Then it cannot write even if it is started again. **If that name is your own**, revoking ends every token you have: do it before you issue the one for step 2.
3. Note the time. Step 6 asks for it.

## 2. Connect

1. In Waymarks: Admin, People and agents, your own name, and issue a token. Copy it.
2. In Keystone: **Memory**, then **Connect Waymarks**. Type the address of your Waymarks, such as `http://127.0.0.1:7878`, and paste the token.
3. Tick the box for the wiki upkeep jobs. They file what arrives into pages. They stay off until step 5.
4. Press **Connect**.

The card says how many pages Keystone can read there. The token you pasted was used for that once and is not kept. If it says Waymarks was not connected, your memory is where it was; put right what it says and press Connect again.

## 3. Let Keystone into a sensitive space, if you have one

Keystone's agents reach your normal spaces only. If a group of your memory is marked sensitive in Keystone, its pages wait until Waymarks has a sensitive space of the same name that Keystone is let into:

1. In Waymarks, make the space, or open it, and mark it **sensitive**.
2. Add it by name to two grants: `keystone-reader` with read and search, and `keystone-intake` with add sources.

Skip this and those pages stay in Keystone's own memory, and step 4 names them.

## 4. Send what Keystone remembers

Still on **Memory**, the Waymarks card says how many pages and notes are not in your Waymarks yet. Press **Send them to Waymarks**.

It says how many went, and names each one that did not, with why. Sending again is safe: what went is not sent twice. A group whose name Waymarks cannot use (it takes lower-case letters, digits and hyphens) is held back and stays here.

They arrive as sources. They can be found in chats at once, and become pages when the upkeep jobs run.

## 5. Switch the upkeep on

On **Scheduled**, open **Wiki upkeep**. On the daily round (upkeep), open **Details** and press **Run now**, look at what it wrote in Waymarks, and then switch it on. It needs a local or trusted model. [wiki-jobs.md](wiki-jobs.md) has the rest.

## 6. Prove it

Tell Keystone something to remember in a chat, so there is something to see. Then, in Waymarks, copy a token of your own again, and in the Keystone folder on a Mac:

    pbpaste | go run ./tools/tenant waymarks writers <tenant-id> "2026-12-20 15:00"

`<tenant-id>` is yours (`go run ./tools/tenant list`), and the time is the one from step 1, in this machine's time. Add `--data <folder>` after `tools/tenant` if your data folder is not the default. In PowerShell start with `Get-Clipboard |`.

It reads Waymarks' own audit log, which nobody can change, and lists everyone who wrote since then and what. It writes nothing and keeps no token. You want the last lines to say:

    Yes: only Keystone's own agents wrote, each doing its own work.

If it says **No**, the name marked NOT KEYSTONE'S is who else wrote. Your own name is there if you added a source or an issue in Waymarks by hand, and that is as it should be. Any other name is a program still writing: revoke its token in Waymarks, note the time, and run this again from then.

Run it again after a day or two of ordinary use. That is the cutover done.

When you are finished, you can revoke the token you issued for yourself, if nothing else of yours uses one.

## The way back

On **Settings**, Memory, set the knowledge store back to **built-in**, or:

    go run ./tools/tenant setting set <tenant-id> knowledge.adapter built-in

Keystone then reads its own memory as you left it, since nothing was taken out of it. What Keystone learned while on Waymarks stays in Waymarks and does not come back with you. To go to Waymarks again, connect again: what went before is not sent twice.

To shut Keystone out of your Waymarks altogether, revoke the tokens of the `keystone-` agents there.
