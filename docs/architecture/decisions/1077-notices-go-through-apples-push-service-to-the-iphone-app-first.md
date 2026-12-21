# 1077. Notices go through Apple's push service to the iPhone app first

December 20, 2026 · decided by the integrator at the owner's word, planning P22-04

## The question

The spec for version five (1h) planned notices as standard web push to the web app saved to a phone's home screen, with no outside account, because the iPhone app was on a free Apple account and a free account cannot receive push. On December 20, 2026 the owner asked whether notifications were set up for the Keystone app, and said: "For notifications lets assume we are going to get developer subscription and update in anticipation". Which way comes first?

## The decision

Apple's push service (APNs) to the iPhone app comes first.

- The owner uses the iPhone app every day, and a paid account gives it push. A web app on the home screen is a second app on the same phone.
- The events that notify, the device rows, the settings and the rule on what a notice may say are the same for both. Web push can be added later as a second sender behind them.
- The app's push is behind a build setting, so it still builds on a free team until the account exists.

## What it costs

- An outside account: the owner's paid Apple Developer membership, and an APNs key kept in the install's secrets.
- Apple's service carries each notice. A notice says its kind and, by `notify.titles`, a chat's title; a chat held for sensitive content never sends its title.
- Until the key is stored, nothing reaches a phone. The sender is proven against a stand-in.

## What would change it

The owner deciding not to buy the account. Then the spec's web push is built behind the same events.
