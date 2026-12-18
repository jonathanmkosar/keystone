# 1027. A test reads a zone's clock from the machine, and does not write its offset down

December 18, 2026 · decided in P22-17, the first run of the tests on a Mac

## The question

Two tests failed on the Mac mini and pass on Windows: `TestAChangeOfTimeZoneMovesTheNextDueTime` in `internal/schedules`, and the import's proof (`importertest.Proof`, which `TestTheProof` and verify's `import` check both run). Each says a schedule at 07:00 in `America/Winnipeg`, the stand-in zone, is due at 13:00 UTC on a day late in November 2026.

Keystone asks Go for a zone, and Go reads the machine's own zone database first and the one compiled into the binary (`time/tzdata`) only where the machine has none. Windows has none, so there the compiled-in one answers, as new as the Go that built the binary. macOS has its own and keeps it current. The Mac's database (2026f) has `America/Winnipeg` at five hours behind UTC all year from November 1, 2026; the one Go 1.27.5 carries has it at six hours behind in winter. On the Mac the schedule was due at 12:00 UTC, which is 07:00 on that clock. Keystone was right and the tests held one database's rules.

## The decision

**A test that means "07:00 on the zone's clock" asks the zone for that instant.** `inZone(t, zone, "2026-11-25T07:00")` in the schedules tests, and `time.Date(..., winnipeg)` in the import's proof, with the proof's clock set from the same zone. The assertions are as exact as before: the instant must equal 07:00 on that zone's clock, and the test that formats the reply still requires the text `07:00`.

**Keystone keeps reading the machine's zone database first.** Nothing in the code changed.

## Why

- The rule under test is "wall-clock time in the person's zone" (decision 0342). What the offset is on a given day is the database's fact, not Keystone's, and governments change it.
- The machine's database is the one its system updates keep current. Forcing the compiled-in one everywhere would make every machine agree and every machine wrong until the next Go release was built in.
- A check that names an instant would have to be edited each time a database learned a new rule for the stand-in zone.

## What it costs

- **Two machines can disagree about a zone for a while.** The same schedule on Windows and on a Mac can fall an hour apart when their databases differ. After moving an install, the next due times were worked out on the old machine and are worked out again only when a schedule runs or changes: the runbook for moving says to look at them.
- **Other tests still write instants down** for zones whose rules both databases agree on today (`America/New_York`, `Europe/Lisbon` and others in `internal/schedules` and `internal/suggestions`). Each holds until that zone's rules change, and is then changed in this way.
- The proof's clock comments that say "09:00 in Winnipeg" beside an instant in UTC are true of the older database only; nothing rests on them.
