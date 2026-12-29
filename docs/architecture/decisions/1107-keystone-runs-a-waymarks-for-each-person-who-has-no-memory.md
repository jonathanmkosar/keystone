# 1107. Keystone runs a Waymarks for each person who has no memory

December 27, 2026 · decided in the knowledge lane, building P12-06

## The question

The owner wants Waymarks to come with Keystone, and each person to have one from their first day. A Waymarks is one program on one data folder with one owner. Who runs it, who gets one, and what is kept?

## The decision

**Keystone's own server runs one Waymarks for each person, as a child program on `127.0.0.1`, when the install's `knowledge.waymarks_for_everyone` is on. It ships off.**

- **Who.** A person whose knowledge store is none and who has given no address. A person on the built-in store, or on a Waymarks of their own, is left as they are.
- **Where.** `data/waymarks/<tenant id>/`, open to the server's user alone.
- **The owner's token** that Waymarks prints once is kept in the person's vault as `knowledge.waymarks.owner`. Decision 1071 keeps no administrator's token, and still holds for a Waymarks a person brings.
- **The program** is the one beside Keystone's own, put there by `release-keystone.sh --waymarks <checkout>`.
- **Its end.** The server now stops its own work when it ends, four seconds at most, and each Waymarks is asked to end first. One a killed server left is ended before another is started on its folder.
- **`knowledge.waymarks_program` is set on this computer only**, as decision 1021 has it: it names a program Keystone runs. The switch itself is the admin's, on the screen.
- **Turned off** it stops them and deletes nothing. Removing a person deletes theirs.

## Why

- One folder has one owner in Waymarks, so sharing an instance would put people's pages behind grants alone.
- No one else holds the owner's token of an instance Keystone made. Not kept, a refused token could never be replaced and the instance would be lost to everyone.
- The person's store is changed only where there was none, so nothing anyone remembers is set aside.

## What the owner was asked

It ships off because of these three. The answers built are the recommended ones, and on December 28, 2026 the owner said yes to turning it on, on these terms. It still ships off: an install whose disk is not encrypted is asked the same.

1. **Waymarks' files are not encrypted.** Keystone seals each person's data on disk (P15-06), and Waymarks keeps plain files. Recommended: accept it on a computer whose disk is encrypted.
2. **The owner's token in the vault.** Recommended: yes, as above.
3. **People who are there already.** Recommended: give one only to those with no memory, as built.

## What was set aside

- **One Waymarks for all, a space each.** A wrong grant would show one person another's pages.
- **A service of the system for each.** It needs a setup on each system, and outlives a release.
- **Waymarks as a package inside Keystone.** Its code is internal to its own module, and its repository is private with no license, so an install of someone else's cannot build it yet.
