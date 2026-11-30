# 0986. A photo's size follows the class of each model its call may reach

November 29, 2026 · decided in P9-06

## The question

How large should a photo go to a model, and who decides? The owner wants sensible defaults, a choice for local models and one for cloud models, and later a size of a model's own on its registry entry.

## The decision

- **Two of a person's own settings.** `uploads.image_max_edge_local` (1024) and `uploads.image_max_edge_hosted` (1568), each the most pixels on a photo's long edge; 0 sends photos as stored. Settings, Photo size sets them with five plain choices: Small (768), Medium (1024), Large (1568), High detail (2576) and Original (0). Any other value can be typed on General, and the screen shows it as the person's own size.
- **By class.** A model of class `local` gets the local size. `hosted` and `trusted` get the hosted one: a trusted model runs somewhere else, on a provider's machines with a provider's limits, and is trusted only with sensitive content, which says nothing about how it reads images.
- **The smallest of the route.** A call is built once and sent to whichever model of its route answers, so a photo goes at the smallest size among them, 0 counting as no limit. A cloud model with a local one behind it is sent the local size, as a call is built for the least of its route for vision and for sensitive content (decision [0323](0323-past-chats-reach-a-call-for-the-least-of-its-route.md)).
- **One seam for a model's own size.** `imageEdge(model, limits)` in `internal/turn/photosize.go` is the only place a model's size is chosen. A registry entry's `image_max_edge`, when `internal/models` has one, wins there over its class's size; nothing else changes.
- **The defaults.** 1024 for a local model: Qwen's vision counts about one token for each 32 by 32 patch, so about 770 tokens for a phone photo instead of about 12,000, which was the owner's measured problem. 1568 for a cloud model: older Claude models shrink anything larger themselves, so 1568 costs them nothing they would not have paid, and the newest high-resolution models, which take up to 2576 at about 4,800 tokens, get about 1,800 instead; a person who wants the finer detail picks High detail.
- **The estimate shown.** The inspector and the screen give about how many tokens a photo costs, from `uploads.image_pixels_per_token_local` and `_hosted` (both 1024, install settings). They change no call.

## Why

- The class already says where a model runs, which is what decides how costly a large image is: a local model pays in minutes and in every other chat waiting behind it; a cloud model pays in tokens and upload time.
- The smallest of the route keeps one rule for everything a call carries, and keeps the bytes the same whichever model of the route answers, so a fallback does not break the cache.
- Each person sets their own sizes because they choose their own trade between detail and speed; the admin's person defaults (P15-03) can set them for everyone who has not chosen.

## What it costs

- A cloud model with a local fallback gets the local size; a person who minds can raise the local size, or leave the local model out of the fallback chain.
- Until the per-model size lands, two cloud models with different limits share one size.
- The token estimate is rough: providers count differently, and Keystone does not ask them.
