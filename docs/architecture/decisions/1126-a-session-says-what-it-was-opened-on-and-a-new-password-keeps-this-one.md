# 1126: A session says what it was opened on, and a new password keeps this one

December 31, 2026. P2-07. [signin.md](../signin.md) has the rules.

| Choice | Taken | Instead of |
| --- | --- | --- |
| What is kept of a device | A few words, "Safari on iPhone" | The browser's own name for itself, which is long and says more than a list needs, or an address, which says where someone was |
| When it was last used | To five minutes, a setting | Exactly, which writes to the database on every call |
| A new password | Asks for the one they have, and counts wrong ones as the door does | The session alone. One left open on a borrowed computer could take the account |
| This device after the change | Stays signed in; every other ends | All end, as when the admin sets one. The person has just proven who they are |
| A person with no password | Sets their first with none asked | Refusing. They sign in through Cloudflare Access, and the admin would have to do it |
| A phone's notices | End with the session that added the phone, by a trigger in the database | Each way out remembering to do it. There are five |

A reply that is already streaming to a device goes on to its end after the device is signed out. Its next call is refused.
