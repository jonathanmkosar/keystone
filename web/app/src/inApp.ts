// Whether this page is open inside the iPhone app, which draws its own bar
// and side menu over it. The app's web view says so with a word at the end
// of its user agent, which every page it opens keeps (the app's
// docs/SERVER-ASKS.md, 2). Nothing is allowed or refused by it: it only
// leaves out the site's header and menu.

export const appWord = "KeystoneApp";

export function inApp(userAgent: string): boolean {
  return userAgent.split(/\s+/).some((w) => w === appWord || w.startsWith(`${appWord}/`));
}
