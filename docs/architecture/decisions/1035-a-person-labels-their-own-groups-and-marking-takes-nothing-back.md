# 1035. A person labels their own groups, and marking takes nothing back

December 19, 2026 · decided in P6-11

## The question

Fixed rule 3 is held by a space's label: content from a sensitive space reaches only models marked local or trusted. Until now only the drills and the checks could set a label; a person had no way to. An export brought in lands in normal spaces (decision 1033), so a group about a person's family is as open as a group about coffee. Who sets the label, from where, and what does setting it do to what already happened?

## The decision

**The person sets it, a group at a time, from the Memory screen.** The store interface gains a capability, `SetLabel`, and one call. The built-in store has it.

**Marking sensitive is done at once. Marking normal is asked about first.**

**Marking changes what happens from the next read, and nothing before it.** No chat is unheld, and nothing sent is called back.

**Nothing guesses.** No group is marked by its name, and the import marks nothing.

## Why

- The label is a statement about the person's own content, and only they know which of it is private. A rule that guessed from a name such as People would be wrong both ways.
- A capability keeps the screen to the interface, as with pages (decision 1033).
- Narrowing is safe to do on one tap. Widening is the one move here that can send private content to a hosted model, so it says so and asks.
- Unholding a chat when a space is marked normal would loosen fixed rule 3 by a side door: the chat was sent the content while it was sensitive, and its history may repeat it.

## What it costs

- **A new install's groups are all normal until the person marks them.** With only local models, as on the owner's install, nothing leaves the machine either way. The day a hosted model is added, what is unmarked may be recalled into a call to it.
- **A page's vector made by a hosted embedding model before the group was marked stays.** The page's words were sent to make it. Nothing removes it.
- **A person can mark a group normal.** That is theirs to do, and fixed rule 3 is about what a label means, not about who may set it. The audit log has the call.
- The label is on the whole group. One private page in a group of plain ones marks them all, or is moved by writing it again elsewhere.
