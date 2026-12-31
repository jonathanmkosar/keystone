# P13-06. Nightly backups

Status: provisional
Lane: core
Depends on: P13-04, P8-03
Owner gate: he names the folder and keeps the key, on the admin's Backups page
Scope: From decision 0263, agreed by the owner on December 31, 2026: everyone is backed up each night, to a folder he names, sealed to a public key whose private half is kept away from the machine, with the last 14 days kept. Off until there is a folder and a key. A failure is said.
Proof: A person backed up by the server is restored on an empty install with the private key, and with nothing else. Old days go and other files stay. A missing folder is said, tried again, and never made. The private key is in no file.

See `docs/architecture/backup.md` and decision 1130.
