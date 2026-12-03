# 1003. The browser is started without Windows' compatibility layer variable

December 2, 2026 · decided as a fix in the agents lane, after P10-21's release

## The question

On Windows, a Keystone or a test run started from some shells could not start its browser: "the browser did not start: the browser has stopped". Verify was red on `tests`, `offline` and `browser use` from Git Bash and green from PowerShell on the same tree, first seen on November 28, 2026. What stops the browser, and where is it put right: in the shell, in the command line, or in what Keystone hands the browser?

## What was found

The shell carried `__COMPAT_LAYER` (here `DetectorsAppHealth`), the variable Windows uses to hand a compatibility layer down to the programs a process starts. Edge 158 started with it set starts itself again as a new process without it, adding `--edge-skip-compat-layer-relaunch` to that process's command line, and the first process ends with exit code 0 after about 30 milliseconds. The new process is not Keystone's child and does not inherit the two pipe handles, so Keystone reads the end of the pipe at once. With the variable removed, or with that switch given, the same start answers over the pipe in about 0.4 seconds.

## The decision

**Keystone leaves `__COMPAT_LAYER` out of the environment it starts the browser with** (`browserEnv` in `internal/tools/browser/proc_windows.go`). Everything else of Keystone's environment is handed on as before. The name is matched in any case, as Windows does.

## Why

- **The pipe is the point.** Decision 0580 drives the browser over a pipe only Keystone's process holds. A browser that starts itself again cannot keep that pipe, so the start must not give it a reason to.
- **Not the switch.** `--edge-skip-compat-layer-relaunch` is Edge's own, undocumented, and means nothing to Chrome or Chromium. The command line is the guard's (`guard.Args`, `guard.CheckArgs`) and stays as it was.
- **Not the shell.** "Run verify from PowerShell" was a rule a person or a session had to remember, and it was forgotten on December 2, 2026, when a release was held up by a red run that the tree did not deserve. A server started from such a shell would also have lost its browser with no test saying why.
- **Nothing the browser needs is lost.** A compatibility layer is for old programs that need Windows to pretend; Edge itself refuses to run under one.

## What it costs

- A person who set a compatibility layer for Keystone on purpose does not get it in the browser. No reason to want that is known.
- Only this one variable is left out. Another inherited setting that makes a browser start itself again would show the same way, and the real-browser tests would notice.
