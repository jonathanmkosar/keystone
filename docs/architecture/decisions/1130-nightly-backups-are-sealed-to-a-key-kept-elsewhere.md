# 1130. Nightly backups are sealed to a key kept elsewhere

Date: 2026-12-31
Status: accepted
Item: P13-06
Takes up: decision 0263

## Context

Decision 0263 left scheduled backups for later: nobody is there at night to type a passphrase, and a stored one protects nothing. It named the way, a public key whose private half is kept away from the machine, and left the owner four questions. He agreed on December 31, 2026, to what was recommended: nightly, to a folder he names, sealed to a public key, the last 14 kept.

## Decision

**A second way to seal, in the same file.** The format's kdf byte is 2: X25519 and HKDF-SHA-256, both in the standard library. The header keeps its size. Where the salt was is a public key made for that file alone. The private key is given where a passphrase would be, so `restore` and `restore --check` need nothing new.

**The key is made by the server and shown once.** A browser can make one itself only on a secure address, and Keystone is often opened by a plain one at home. So the private half is in the server's memory for the length of one answer. It is written nowhere: no setting, no log.

**The file is read back before it gets its name.** The writer still has that file's own keys, which cannot be made again without the private half.

**Days are kept, not files**, so backing up by hand a few times does not push out the nights before. Only files with a person's own name and a time in it are removed.

**The folder is never made.** One that is missing may be a disk that is not plugged in, and a folder in its place would hide that. It may not be inside the data folder.

**A failure is said to each person it touches**, on their list of problems, without the reason, which names a place on the admin's computer. The admin's page has the reason. It is tried again after an hour, for those who still lack that night's.

**The folder and the key can be set in the browser**, by the admin account alone, and each change is in the admin's log. Someone who took that account over could seal backups to a key of their own, and would still need the files, which are on the server's disk.

## Consequences

- Without the private key nothing opens these backups. A new key opens only what is made after it.
- X25519 is not safe against a large quantum computer. The kdf byte leaves room for another.
- What is the install's own and no person's is not in them, as before: the backup runbook lists it.
