# Working on Keystone

Read [`AGENTS.md`](AGENTS.md) and [`docs/plan/LOOP.md`](docs/plan/LOOP.md) first. The rules that matter most: invented data only, no secrets in the repo, values someone might change are settings and not constants, nothing is committed or released with a red quick gate (`go run ./tools/verify -quick`), and every check runs before an item is handed over and again after each release.

## The project scripts

    go run ./tools/rebuild     build, then verify
    go run ./tools/verify      run the standing checks (-quick: the gate before a commit or a release)
    go run ./tools/smoke       ask a running server, or a build on test data, whether it works
    go run ./tools/doctor      where the work stands, and what each lane can pick up next
    go run ./tools/snapshot    one hash for the source tree
    bin/keystone settings      print every setting, its default and who may change it

## Where things are

    cmd/keystone/          the binary: the server and the command line
    internal/              the code behind it, one folder per part
    settings/              every setting, one file per lane
    web/                   the web interface
    tools/                 the project scripts above
    fixtures/test-tenant/  invented data for the standing checks
    design/                the mark, the colours, the mockups and the homepage graphic
    docs/architecture/     overview, one file per part, decisions/
    docs/plan/             PLAN.md, PARALLEL.md, LOOP.md, STATE.md, items/
    docs/journal/          one entry per loop, never edited afterwards
    docs/runbooks/         how to back up, restore, add a person, add a model
