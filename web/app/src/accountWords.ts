// The words of Settings, Password and devices (P2-07), and what a new
// password is refused for before it is sent. The iPhone app says the same.

type Device = { device?: string; method: string; created: string; seen?: string; current: boolean };

export function deviceName(d: Device): string {
  return d.device || "A device Keystone does not know";
}

const methods: Record<string, string> = { password: "with your password", passkey: "with a passkey", "cloudflare-access": "through Cloudflare Access" };

/** "Last used 3 hours ago · signed in with your password on Nov 2". ago is given its words by the page. */
export function deviceLine(d: Device, ago: (iso: string) => string, day: (iso: string) => string): string {
  const how = methods[d.method] ?? "";
  const signedIn = `signed in ${how ? `${how} ` : ""}on ${day(d.created)}`;
  if (d.current) return `This device · ${signedIn}`;
  if (!d.seen) return signedIn[0].toUpperCase() + signedIn.slice(1);
  // Inside the sentence the words are small, and a month keeps its capital.
  const when = ago(d.seen);
  return `Last used ${when === "Just now" || when === "Yesterday" ? when.toLowerCase() : when} · ${signedIn}`;
}

/** What is wrong with a new password, or nothing. */
export function passwordProblem(next: string, again: string, least: number): string {
  if ([...next].length < least) return `Use ${least} characters or more.`;
  if (next !== again) return "The two do not match.";
  return "";
}

/** What was done, once a password is changed. */
export function changedWords(ended: number): string {
  if (ended === 0) return "Changed.";
  return `Changed. ${ended === 1 ? "1 other device was" : `${ended} other devices were`} signed out.`;
}
