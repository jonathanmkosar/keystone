# 0825. The memory pass reads the reply with get_location's positions taken out

November 28, 2026 · decided in P10-08

## The question

Decision 0600 stands: the memory pass never sees a position. With P10-06 that held by construction, since the line lived beside the message, not in it. `get_location`'s result is a tool result, which the pass does not read, but a model that read it may write the coordinates into its reply, which the pass does read. How does 0600 keep holding?

## The decision

- `exchange` (`memory.go`, one added line) passes the reply through `withoutPositions` before the pass reads it: every position the turn's calls read, from `location_answers`, is replaced by "[a position]".
- Each coordinate is taken out as it was written with its decimals (12.30), as Go writes it (12.3), and without its sign (45.68 for -45.68), the longest first, so "-45.68" goes whole before "45.68" is looked for.
- The person's message is left as it is: words they typed are theirs.

## Why

- The pass turns an exchange into lasting facts. A position in a fact would outlive `location.keep_for` and reach every later call through recall, which is the tracking the brief leaves out.
- Taking out only the numbers the turn read, rather than anything that looks like a coordinate, leaves the rest of the reply as it was, prices and times included.

## What it costs

- A model that writes the position another way (in degrees and minutes, or a place name it worked out) is not caught. The pass is told nothing of the position, and its prompt asks for durable facts, so a passing position is unlikely to be kept; the standing check reads the source line.
- A number in the reply equal to a coordinate, such as a price of 12.35, is taken out too.
