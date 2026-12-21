# Notices on the iPhone

For the owner. After this, Keystone sends a short notice to the phones in the Keystone app when a card waits for an answer, a reply finished, or a task or research finished, while the app is not open on that chat. [notify.md](../architecture/notify.md) says how it works, and decision [1077](../architecture/decisions/1077-notices-go-through-apples-push-service-to-the-iphone-app-first.md) why Apple's push service.

It needs a **paid Apple Developer membership**: a free team cannot receive push. Until then the server side is built and checked against a stand-in, and the app builds without push.

Nothing here is kept in the repo. The key goes into the install's secrets, `data/admin/secrets.bin`, sealed under the install master key, and is never printed again.

## 1. Make the key in the Apple Developer site

Signed in at developer.apple.com, under **Account**:

1. **Certificates, Identifiers & Profiles**, then **Keys**, then the **+** button.
2. Give it a name (such as "Keystone notices"), tick **Apple Push Notifications service (APNs)**, and under Configure choose **Sandbox & Production**, so one key serves a build from Xcode and one from TestFlight.
3. **Continue**, then **Register**, then **Download**. The file is named `AuthKey_<key id>.p8`. Apple lets you download it **once**: keep it somewhere only you can read until step 2 is done.
4. The **Key ID** is on the key's page: ten capital letters and digits.
5. The **Team ID** is under **Membership details** in the account: ten capital letters and digits.

The app's **bundle id** is under **Identifiers**: the App ID of the Keystone app. Its **Push Notifications** capability must be ticked there (Xcode does it when the capability is added to the app). Keystone does not need the bundle id here: the app sends it when it adds the phone.

## 2. Give the key to Keystone

On the machine Keystone runs on, from the repo:

    go run ./tools/tenant notify key ~/Downloads/AuthKey_<key id>.p8 <key id> <team id>

It checks the file is an Apple push key and the two ids have Apple's shape, keeps all three in the install's secrets, and says the key id back. Nothing else is printed. A running Keystone uses the key from its next notice: no restart is needed.

Then move the `.p8` file out of Downloads, to where only you can read it, or delete it: Keystone no longer needs it, and Apple will not give it again (a new key can always be made).

## 3. Check it with Apple

    go run ./tools/tenant notify key --check <bundle id>

It signs a token with the key and asks Apple's sandbox host about a device no phone has, so nothing is sent anywhere:

- "Apple took the key" means the key, the key id and the team id are right.
- "Apple refused the key" names Apple's reason, such as `InvalidProviderToken`: check the ids, and that the key has APNs ticked.
- "the app's bundle id is not one this key's team may send to" means the bundle id belongs to another team.

`go run ./tools/tenant notify status` says whether a key is kept.

## 4. Turn it on in the app

In the Keystone app (built with `KEYSTONE_PUSH = YES` in its `Local.xcconfig` and signed with the paid team): the first time a reply or a card would have sent a notice, the app asks for permission; allow it. Then, in the app's Settings, the Notices row shows the phone and **Send a test notice**. The notice should reach the lock screen within seconds, and tapping a real one opens its chat.

A build from Xcode uses Apple's sandbox, and TestFlight and the App Store use production; the app tells Keystone which, and one key serves both.

## Your settings

Each person's own, in Settings (they land under System and limits until the screen gives them a section of their own):

- **Notices on your phone** (`notify.on`), on.
- **What sends a notice** (`notify.kinds`): `approval,reply,job`.
- **Notify of replies after** (`notify.after`): 30s; a quicker reply sends none.
- **Least time between notices** (`notify.gap`): 2m for each chat.
- **Quiet hours for notices** (`notify.quiet_hours`): empty; such as `21:00-07:00`, in your time zone (`agents.time_zone`). Replies and tasks in those hours send one notice for each chat when they end.
- **Waiting cards in quiet hours** (`notify.cards_in_quiet`): on.
- **Chat titles in notices** (`notify.titles`): on. A chat that holds content from a sensitive space, and an incognito chat, never send their title.

## When a notice does not come

- `GET /api/v1/me/devices` (the app's Notices row) shows `ready: false`: the key is not kept; step 2.
- The phone is not listed: the app has not added it; open the app with notices allowed.
- The row's last outcome is `refused`: the person's audit log has an `apns_send` entry with Apple's reason. `BadDeviceToken` or `Unregistered` removes the phone, and the app adds it again at its next launch.
- Nothing in the audit log: no notice was due. The server's log says why, in a line starting `notices:`: the chat was open on a screen, it was within `notify.gap`, the reply was quicker than `notify.after`, or quiet hours held it.

## Taking it away

Making a new key in the Apple Developer site and running step 2 again replaces the old one. Revoking the key there stops every notice at once.
