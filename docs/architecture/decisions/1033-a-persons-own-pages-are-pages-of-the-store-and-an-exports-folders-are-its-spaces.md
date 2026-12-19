# 1033. A person's own pages are pages of the store, and an export's folders are its spaces

December 19, 2026 · decided in P6-09

## The question

The owner asked for Keystone's memory to look and work as the memory of the assistant he uses elsewhere does: groups of named pages, each with a line saying what it is and when it changed, opened to be read and changed. He gave its export, a zip of Markdown pages, to fill his own Keystone from. Where do such pages live, what is the line under the title, and how does a folder of files become a store?

## The decision

**They are pages of the knowledge store.** No new table and no second memory. The store interface gains one capability, `WritePage`, with `WritePage` and `RemovePage`. The built-in store has it. Waymarks and `none` do not.

**The line under a title is the page's opening line**, its first paragraph when that is plain words. It is part of the body. `knowledge.Entry` carries it as `Summary`, with `Updated`, so a list needs one call.

**An export's folders become spaces.** A file at the top goes to `you`; `topics`, `areas` and `people` become spaces of those names; each folder of `projects` becomes a space of its own name; any other folder becomes a space of its name. The kind follows the folder.

**Bringing in replaces by place.** A page at the same space and path is replaced and keeps its id. The same export twice changes nothing.

**New spaces are normal ones.** The import marks nothing sensitive, and a space that is sensitive already keeps its label.

**The import is code, not a model.** It is bounded by the ordinary limit on a request and two limits of its own.

**The Memory screen follows the owner's reference.** P6-07's screen was provisional on a mockup that was never drawn. The owner's screenshots of December 18, 2026 are the reference now, drawn from Keystone's own tokens.

## Why

- A page of the store is already found by recall, listed in the map and embedded. A separate memory would need each of those built again, and a person would have two places to look.
- A capability keeps callers to the interface. The Memory screen asks what the store can do and never which store it is.
- An opening line held in the body is there for every store, Waymarks included, and is searched with the rest. A field of its own would be the built-in store's alone and a second thing to keep in step.
- Spaces are how the store already groups and labels. A group that is a space can be made sensitive as a whole, which is how fixed rule 3 is held.
- Replacing by place lets a person bring a newer export in over an older one without doubling anything.
- Marking spaces sensitive by guessing from their names would be wrong often enough to be worse than not guessing. The person's own choice is the next piece.

## What it costs

- **A page that opens with a list has no line under its title.** The wiki jobs' compiled pages may open either way.
- **Listing the catalog reads every page's body** in the built-in store, to take its opening line. That is fine at hundreds of pages and would want a stored column at tens of thousands.
- **A removed page comes back** if the export that held it is brought in again.
- **Everything brought in is in normal spaces**, so with a hosted model in the registry its words may be recalled into a call to that model, as any normal space's are. The owner's install has only local models today. Marking a group sensitive from the screen is not built yet.
- **Project folders become spaces, not Keystone projects.** A person's Keystone projects have their own knowledge files (P9-01); tying a group to a project is left for later.
- The titles of pages named only by their file are guessed from the file's name, with a short list of words to capitalise.
