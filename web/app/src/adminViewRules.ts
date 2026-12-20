// What the admin's view screens work out (P15-04), with no browser and no
// React, so Node's own test runner runs it as it is:
// web/app/test/views.test.ts. docs/architecture/views.md.

/** How one view stands for one person: as their set says, added on top, or taken away. */
export type Standing = "set" | "added" | "removed";

type Given = { add: string[]; remove: string[] };

/** A removal wins over an addition, as the server has it. */
export function standingOf(p: Given, id: string): Standing {
  if (p.remove.includes(id)) return "removed";
  return p.add.includes(id) ? "added" : "set";
}

/**
 * What changes when a view is switched for a person: the new values of
 * views.add and views.remove, or null for one that stays. A view their set
 * gives is taken away or left as the set says; one it does not give is
 * added or left as the set says.
 */
export function switched(p: Given, v: { id: string; in_set: boolean }, on: boolean): { add: string | null; remove: string | null } {
  const without = (list: string[]) => list.filter((x) => x !== v.id);
  const add = on && !v.in_set ? [...without(p.add), v.id] : without(p.add);
  const remove = !on && v.in_set ? [...without(p.remove), v.id] : without(p.remove);
  const said = (next: string[], was: string[]) => (next.join(",") === was.join(",") ? null : next.join(","));
  return { add: said(add, p.add), remove: said(remove, p.remove) };
}

/** A set's name as the server takes it. */
export const setNameShape = /^[a-z][a-z0-9-]{0,31}$/;

export function nameProblem(name: string, taken: string[]): string {
  if (name === "") return "";
  if (!setNameShape.test(name)) return "Use lower-case letters, digits and hyphens, starting with a letter, at most 32.";
  return taken.includes(name) ? "There is a set of this name already." : "";
}
