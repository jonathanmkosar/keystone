# 0875. A check opens the sign-in view where the check is, and Keystone reads the page by the guard, page by page

November 28, 2026 · decided in P10-10

## The question

Sites sign in over several pages (a user name page, a password page, a code page), and some put a bot check or a passkey in the way. How does Keystone follow them, and what does the person do when it cannot?

## The decision

- Keystone **reads each page by the guard**: the fields it would type into (`guard.PasswordInput`, `UsernameInput`, `CodeInput`), a sign-in link on the site for a page with no form, and the words of a check ("captcha", "not a robot", "passkey", "security key", "unusual activity" and the like). It types what the page asks for, presses the form's own button with a real click (or Enter in the field when there is none), and waits for the page to change: its address, title, text or fields, or the page's time. It follows at most **`agents.browser_signin_steps` pages** (4 as shipped).
- **A refused password** is the password page again after it was sent: the sign-in card comes back, saying the site did not take it, with the user name filled. A refused code brings the code card back.
- **Signed in** is a page with nothing Keystone knows after the password, a code or a check: the site is marked signed in, its cookies are kept (decision 0852), and the result says "Signed in to yahoo.com as j…@…".
- **A check, a passkey, a new password, or a page after the user name with nothing Keystone knows** shows the check card. Before it, what the sign-in has so far is kept for the site, sealed, and the next sign-in view of the site opens at the page of the check (`Pool.viewAddress`, read once), not the front page. **Open the sign-in view** opens P10-09's view over the chat; Done there answers the card, and the call goes on from where the sign-in began. **Done** on the card itself (for a site that asked the person to approve on their phone) looks at the page again. The agent never touches the check.

## Why

- A page the agent's model reads is outside content; a page Keystone reads to sign in is read by plain rules, with no model, so it cannot be argued with. Following the site page by page is what the owner asked for: "the system handles the rest".
- Opening the view at the check, with the sign-in's cookies, saves the person starting again from the front page.

## What it costs

- A site that changes its sign-in in place without changing its text, its address or its fields is waited on for the page's time (`agents.browser_page_timeout`) before it is read again. A check Keystone does not recognise by its words is read as a page with nothing it knows.
