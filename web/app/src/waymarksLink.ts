// Where Waymarks' own pages open from Keystone, while Waymarks is the person's
// knowledge store: at knowledge.waymarks_web_address when they gave one, or
// else inside Keystone at /waymarks/ when Keystone runs their Waymarks for them
// (P12-06), or else at knowledge.waymarks_address. Only an http or https
// address is linked, with no name or password in it, so a setting can never
// become a script link. Pure, so it is tested without a page.

type Named = { key: string; value: string };

/** Where the person's own Waymarks opens inside Keystone. */
export const insideAddress = "/waymarks/";

/**
 * The address to open, or "" when there is none to show. inside is what
 * GET waymarks says: where Keystone serves the person's own, or "".
 */
export function waymarksLink(settings: Named[], inside = ""): string {
  const get = (key: string) => settings.find((s) => s.key === key)?.value.trim() ?? "";
  if (get("knowledge.adapter") !== "waymarks") return "";
  const own = get("knowledge.waymarks_web_address");
  if (own === "" && inside === insideAddress) return insideAddress;
  const address = own || get("knowledge.waymarks_address");
  if (address === "") return "";
  let url: URL;
  try {
    url = new URL(address);
  } catch {
    return "";
  }
  if ((url.protocol !== "http:" && url.protocol !== "https:") || url.username !== "" || url.password !== "") return "";
  return url.href;
}

/** How a link to it opens: inside Keystone in place, and another site's in a new tab. */
export function waymarksTarget(link: string): { target?: string; rel?: string } {
  return link === insideAddress ? {} : { target: "_blank", rel: "noopener noreferrer" };
}
