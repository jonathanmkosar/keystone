// A Waymarks of a person's own, run by Keystone (P12-06, decision 1131): the
// admin offers it once for everyone, and each person decides. The call's
// answer and the words for it, for Settings, Connectors and for Memory. Pure,
// so it is tested as it is.

/** GET waymarks, and POST waymarks, which gives the person theirs. */
export type OwnState = {
  /** The admin offers it, and this computer can run it. */
  offered: boolean;
  /** The person's knowledge store is Waymarks. */
  using: boolean;
  /** Where the one Keystone runs for them opens, or "". */
  open: string;
};

export const ownRoute = "/api/v1/waymarks";

/** The admin's switch that offers it. */
export const offerKey = "knowledge.waymarks_for_everyone";

export function ownState(data: unknown): OwnState {
  const d = (data ?? {}) as Partial<OwnState>;
  // One that is being left still runs for a moment, and is not to be opened.
  const using = d.using === true;
  return { offered: d.offered === true, using, open: using && typeof d.open === "string" ? d.open : "" };
}

/** How it stands, in two words and a line, and what the person can do about it. */
export function ownWords(s: OwnState): { pill: string; good: boolean; line: string; act: "use" | "leave" | "admin" } {
  if (s.using) return { pill: "In use", good: true, line: "Your memory is kept in Waymarks.", act: "leave" };
  if (s.offered) return { pill: "Not in use", good: false, line: "Keystone runs one for you. There is nothing to set up.", act: "use" };
  return { pill: "Not set up", good: false, line: "Not turned on here yet. The admin does it once, for everyone.", act: "admin" };
}
