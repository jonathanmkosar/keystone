# 0852. A site's cookies are sealed with the person's files key, one file a site, always

November 28, 2026 · decided in P10-09

## The question

Where are a signed-in site's cookies kept between browsers, how are they kept safe, and when are they read and written?

## The decision

- **One file a site**, `browser-sites/<site id>` in the person's files folder (`Store.FilesFolder`), holding the site's cookies as JSON (name, value, domain, path, expiry, secure, http-only, same-site) with the tenant id and the site's domain.
- **Always sealed** with `atrest.Keys.SealFile` under the person's files key (decision 0661), derived from their own data key with `Vault.Subkey(atrest.Purpose)`, the same keys P15-06 seals their folder with. A plain person's file is sealed once, and a sealed person's twice: their folder seals what it is given, and its name on disk is a keyed hash. When a plain person is sealed at the first start, the file is sealed again under its keyed name like any other file. So a value is never on disk in plain text, and another person's file does not open with this person's keys (fixed rule 1).
- **Read at start**: when the browser starts for a turn, or for the sign-in view, each listed site's file is opened, cookies that expired or are not for the site's names are dropped, a file that does not open is left out, and the rest are set before the first page.
- **Written after each call, and at Done**: after every call of a signed-in browser, each signed-in site's cookies are written when they changed (a digest kept in memory), so the end of a turn, the idle close and the server's stop lose nothing; Done writes the view's site too. A site whose cookies are all gone (the site ended the sign-in) loses its file. A browser closed by the guard (a cookie of an unlisted site) writes nothing more. Forget closes the person's browser first, then removes the file and the row.
- **Only listed sites' cookies.** A cookie of no listed site is never kept, so a second site that sets a cookie during the sign-in keeps nothing.
- **Session cookies are kept** with the others: a site's sign-in often rests on them, and the person asked for the sign-in to last until they forget the site or the site ends it.

## Why

- **The files key is the person's**, held by the operating system's keeper through their data key, and P15-06 already proves it on files of every size; nothing new is invented.
- **Sealed for a plain person too**: the item's proof is that no value is on disk in plain text, whatever `encryption.at_rest` says.
- **After each call** rather than at close: the idle close and the server's stop have no store at hand, and a write per call that changed something is small.

## What it costs

- A sealed person's file is sealed twice. It is a few kilobytes.
- A file the person's keys cannot open (copied from another person, or after a restore under other keys) is dropped silently at start; the person signs in again.
