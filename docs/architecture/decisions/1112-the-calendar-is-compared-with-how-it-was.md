# 1112: The calendar is compared with how it was, and the inbox is on from the start

December 30, 2026.

## The question

P22-10 asks Gmail and the calendar what is new. The spec has the calendar read by Google's list of changes, with a comparison only if that does not work under Keystone's permission. And it ships `signals.on` as off.

## The choice

**The calendar is always compared**, never read by the list of changes. That list says an event was touched, not what it was before or whether it is new, so a copy of the calendar was needed either way. With the copy, the comparison alone is enough. It is one request every two minutes for most people, and one path to prove instead of two.

- An event that only came near enough to be read is not new: Google says when it was last touched.
- An event that is no longer where it was is asked for by its id, so one moved past the days that are read is "moved" and not "cancelled".

**`signals.on` ships on.** It does nothing until the person connects Google themselves, it only reads, and what it keeps stays in their sealed folder. The owner's rule is that features are on from the start.

**A message's Date header is not believed.** Anyone can write any date there. Gmail's own time of arrival is used.

**A source that fails is asked less often**, twice as long each time up to an hour, so a sign-in that ended does not fill the audit log.
