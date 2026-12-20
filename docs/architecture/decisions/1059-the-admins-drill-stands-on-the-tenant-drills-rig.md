# 1059. The admin's drill stands on the tenant drill's rig

December 20, 2026 · decided in P15-05

## The question

The second part of `admin isolation` needs a person with marker words in everything, the real server and its log. `internal/isolationdrill` has that, for a second person's tries. Is the admin's drill a package of its own, and what does it mark?

## The decision

- **The same package, rig and first person**, in a file of its own. The caller makes the admin account, so `adminWriters` still lets only the command line and the check make one.
- **Titles and names are marked here.** The tenant drill leaves them plain, since its second person may know them.
- **Failures are part of the filling.** The model fails by what it was sent, and the connector and the search repeat their input.
- **The admin's shared connector and search provider are used by the person**, since their state is the one thing a person's calls move that an admin reads.
- **The drill proves its premise**, and an admin route with no call, or none that is answered, fails it.

## Why

- A person filled twice in two places would drift, and the newer kinds of content would be in one of them.
- The log's leaks were all in failures. A drill of things that go well found none.
- A mark that is nowhere, or a route that only refuses, passes a search for marks and proves nothing.

## What it costs

- `admin isolation` takes about seven seconds more.
- Names a person gives a connector, a secret or a model are not marked: their routes have the name in the path, and the server's log holds the path.
