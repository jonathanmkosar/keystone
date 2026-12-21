# 1079. The APNs key is the install's, and the bundle id is the phone's

December 20, 2026 · core lane, P22-04

## The question

Apple's push service needs a signed token from a `.p8` key (its key id and team id) and, with each notice, the app's bundle id as `apns-topic`. Where does each live?

## The decision

- **The key is the install's**: three secrets in the install vault (`data/admin/secrets.bin`), `notify.apns_key`, `notify.apns_key_id` and `notify.apns_team_id`, stored by `tools/tenant notify key` and never shown again. One key serves every person's phones, as one paid account does. The server reads the vault at each notice, so a key stored while it runs is used from the next notice.
- **The bundle id is the phone's**: the app sends it when it adds itself (`topic`), and it is kept in the device row. It is not an install setting, so nothing that belongs to one install sits in a committed default, and a second build of the app with another bundle id works beside the first. Apple's service refuses a topic the key's team does not own, so a wrong one costs a refused notice and nothing more.

## What it costs

- A key id and a team id are not secret, but they are kept beside the key so the three cannot drift apart.
- `notify key --check` can only say a token was accepted, by sending a silent push to a device token of zeros at the sandbox: Apple answers about the device after it has accepted the token. With a bundle id it also says whether the team may send to it.

## What would change it

A second sender (web push) would keep its own key beside this one.
