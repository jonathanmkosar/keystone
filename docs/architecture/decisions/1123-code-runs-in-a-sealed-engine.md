# 1123: Code runs in a sealed engine, not a sealed machine

December 30, 2026. P25-01. The research the plan asked for, done on the Mac mini. [sandbox.md](../sandbox.md) has the rules.

| Way | For | Against |
| --- | --- | --- |
| **QuickJS as WebAssembly, in Go** (chosen) | Nothing to install. The same on the Mac, Windows and Linux. Reaches nothing unless handed it. Starts in 0.3 seconds. | JavaScript only |
| The system's Python under `sandbox-exec` | Python and its library | Python is not on every Mac, and Windows has no such thing. The walls are a list of what is forbidden, which can miss one |
| Apple's containers, or Docker | Any language, a machine of its own | A large install, an image to keep, seconds to start, and none was on this Mac |

**What code reaches is given, not forbidden.** The older plan ran scripts on the host with safeguards, and its review found that would not protect keys or another person. An engine with no doors needs no list of doors to lock.

**A helper process as well.** If the engine has a fault, the fault is in a process with no keys, no environment and a few seconds to live, and on a Mac the system holds it. It also means that code which eats memory cannot take the server with it.

**Its calls are ordinary calls.** Code that loops over tools is worth much more than code that only computes. Each call passes the same rule, so code is not a way round it. Nobody can be asked in the middle of a run, so what would ask is refused.

**It does not ask first.** It changes nothing outside Keystone, like an artifact (decision 0420).

New modules: `github.com/fastschema/qjs` (MIT) and `github.com/tetratelabs/wazero` (Apache 2.0).

Tried and stopped: endless loops, a slow pattern, memory without end, endless recursion, reading `/etc/hosts`, the environment, importing the engine's own `os` and `std`, `fetch`, and breaking out of the wrapping function.
