# Adding a tenant

A tenant is one person. Adding one creates their folder, their database and their entry in `keystone.json`.

1. Stop Keystone if it is running. The registry is read when the server starts.
2. From the repo folder, run:

       go run ./tools/tenant add "Their Name"

   It prints the new tenant's id, sixteen hex characters.
3. Check it:

       go run ./tools/tenant list

4. Start Keystone again.

To use a data folder other than the `data.dir` setting, add `--data <folder>` before `add` or `list`.

The name is a label and can be 1 to 100 characters. The id never changes and is the name of the tenant's folder under `tenants/`. A name is changed, and a tenant removed, as the last two sections say.

## Giving them a password

A new tenant has no password and cannot sign in until it has one. This is also how to replace a password that was forgotten or may have leaked.

1. Run, with the id from `list`:

       go run ./tools/tenant password <tenant-id>

2. Type the password and press Enter. It shows on the screen as you type, so do it where nobody is watching, and clear the screen after.
3. It prints `Password set`. Every session that tenant had is ended, and they sign in again with the new password.

A password has at least 12 characters (the `signin.password_min_length` setting). The password is never given as an argument, because arguments stay in the shell's history. To pipe it in from a password manager, send one line to standard input. In Windows PowerShell 5 as it comes, a piped password must be plain ASCII letters, digits and signs: any other character arrives as a question mark, and the password that is set is not the one that was sent.

## Changing their name

1. Stop Keystone. A server that is running keeps the old name, and writes it back the next time it saves the list.
2. Run, with the id from `list`:

       go run ./tools/tenant rename <tenant-id> "Their New Name"

3. Start Keystone again.

Only the label changes. Their id, password, chats and keys are as they were.

## Removing them

Removing a tenant deletes everything they have on this install: their chats, files, memory, settings and keys. It is not undone. If anything of theirs may be wanted, make a backup first ([backup-and-restore.md](backup-and-restore.md)).

1. Stop Keystone, and keep it stopped until the removal is done.
2. See who the id is. This removes nothing:

       go run ./tools/tenant remove <tenant-id>

   It prints their name, when they were added, how much their folder holds, and the command for the next step.
3. Remove them, by giving their name as well, exactly as it was printed:

       go run ./tools/tenant remove <tenant-id> "Their Name"

4. Check with `go run ./tools/tenant list`, and start Keystone again.

What is left, for you to delete by hand if you want it gone:

- Backups of them, wherever they were written, and the ones made before encryption in `data/backups/before-encryption/`.
- The copies a release made in `data/backups/before-release/`.
- Anything the admin keeps for them, such as a search provider. The admin's General screen lists it under "For people who are gone", with a remove button.

| Message | What to do |
| --- | --- |
| is "…", not "…", so nothing was removed | The name given is not that tenant's. Check the id, and copy the name from step 2. |
| its folder could not be moved aside | The server has it open. Stop the server and remove again. |
| is not on the list, and a folder of that name is in the data folder | A removal was cut short. To delete the folder, give the id twice: `go run ./tools/tenant remove <tenant-id> <tenant-id>`. |
| Their folder was moved aside and could not be deleted | They are removed. Delete the folder it names by hand. |
