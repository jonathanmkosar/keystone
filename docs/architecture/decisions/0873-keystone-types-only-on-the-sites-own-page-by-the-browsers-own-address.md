# 0873. Keystone types a saved value only on the site's own page, by the browser's own address, over https

November 28, 2026 · decided in P10-10

## The question

A look-alike page of another host can copy a site's sign-in exactly, and a page can say anything about itself. How does Keystone make sure a password saved for yahoo.com goes only to yahoo.com?

## The decision

- The rule is in the guard (`guard.CheckFill`, `internal/tools/browser/guard/fill.go`), which imports nothing of Keystone's: a value is typed only when the tab's address, **read from the browser itself** (`Target.getTargetInfo` over the devtools pipe, never the page's script and never the model's input), is secure and its host is the saved site or a name under it.
- The address is read **at the moment of typing**: `Fill` reads it, focuses and reads the field, reads it again, and types only when both reads agree and pass the rule. A page that moves in between gets nothing.
- **Secure** is https, or http to `localhost` or a name under `.localhost`, which the browser takes to this machine itself and which never leaves it: a secure context, as browsers count one. In use the browser opens no local address at all (web_fetch's host rule), so this lets only the tests on this machine through.
- **Into the guard's fields only**: a password into a real password input (`type=password`, not `new-password`), a user name into a sign-in, email or user-name field (a field of the sign-in form that does not say it takes a user name, such as a box for a picture's letters, gets nothing), a code into a one-time-code field or a field that names itself a code. Never a payment field. A page that asks for a new password, or shows two password fields, goes to the person.
- The tool's own check comes first: before anything is read or asked, a page whose host is not under the site ends the call with "The page is on harbour-login.example, not on harbour.example, so Keystone typed nothing", and the person is not asked for a password for it.
- `browser_type` and `guard.CheckType` are unchanged: the model still types into no password, code or sign-in field.

## Why

- Fixed rule 2's spirit: content the agent read never chooses where a secret goes. The host is the one thing a page cannot fake about itself when it is read from the browser; everything a page says (its title, its logo, its form) can be copied.

## What it costs

- A site whose sign-in lives on a host outside its main domain (a separate identity domain) cannot be signed in to with a password saved for the main domain; it is listed by the sign-in host's own domain instead. A sign-in form inside a frame is not read, and goes to the person in the sign-in view.
