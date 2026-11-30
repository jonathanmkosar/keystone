# P9-06. Photo size

Status: provisional (the settings mockups, P1-07, for the screen; the owner's look at a photo's reply time on his Mac mini)
Lane: core
Depends on: P9-02
Owner gate: The settings mockups (P1-07), for the screen only.
Built without the gate: The server side and its tests; the Photo size screen built from the design tokens with no mockup, marked provisional.
Scope: Photos are shrunk before they are sent to a model, with defaults by the model's class and a screen to change them. Asked for by the owner on November 29, 2026.
Proof: A photo larger than the limit reaches a model with its long edge at the limit, upright, as the same bytes on every turn; the stored original is untouched; an image that cannot be read goes as stored.

See `docs/plan/PLAN.md` for the design this item delivers, and `docs/plan/PARALLEL.md` for lanes and gates.

## Why

Measured on the owner's install on November 29, 2026. His local model is Qwen 3.8 27B on a Mac mini through Ollama (the Chat Completions adapter, class `local`). A full-size iPhone photo, about 4032 by 3024, became about 12,000 prompt tokens there: a chat with one photo went from 5,700 to 22,000 tokens, replies went from 4 to 65 seconds to 2 to 5 minutes, and since Ollama answers one call at a time every other chat queued behind it. The photo is sent again with every later turn of that chat. Qwen counts roughly one token for each 32 by 32 patch, so 1024 pixels on the long edge is roughly 800 to 1,000 tokens. Anthropic resizes on its side (past 1568 pixels on older models, 2576 pixels and about 4,800 tokens on the newest high-resolution ones) and its SDK does not resize, so Keystone uploads the full bytes and, on a high-resolution model, pays for up to about 4,800 tokens an image.

## Plan and result

### Plan (core lane, November 29, 2026)

Branch `core/p9-06-photo-size`, cut from `reboot` at f59c113. `internal/models` is being changed by another lane, so this item does not touch it.

1. **Shrink at send time, not upload time.** The stored upload stays as it came: shown in the chat, downloadable, its hash its id. When `uploads.Prepare` reads an image upload's bytes for a call, it asks for the image at the call's size (`uploads.ImageSize`, carried on `uploads.Route`): its long edge at most `MaxEdge`, never enlarged; a JPEG turned upright by its EXIF orientation (an iPhone photo is stored sideways with an orientation tag); a JPEG written back as a JPEG at `Quality`, and a PNG or GIF as a PNG, which keeps transparency and keeps text in screenshots sharp. An image that needs nothing (small enough and upright) goes as stored. One that cannot be read (WebP, which the standard library does not decode, or a broken file) goes as stored, as today, and the reason is logged once.
2. **The standard library only.** A small area-averaging scaler (each output pixel the weighted mean of the source pixels it covers, which is the right filter for shrinking) and a short EXIF reader, in `internal/uploads/shrink.go` and `exif.go`. No new module: decision record.
3. **Each size kept once.** A new table, `upload_variants` (migration `20261129T160000_upload_variants.sql`), keeps each upload's bytes at each size, keyed by its hash, the edge and the quality, so every turn of a chat sends the same bytes and the provider's prompt cache holds (Ollama's and Anthropic's alike). A row with no bytes says "send as stored", so a small photo is not decoded again on each call. The rows go when the last upload of that hash goes (a trigger on `uploads`, which a chat's deletion reaches by its cascade). They are in the tenant's database, so they are encrypted at rest with it.
4. **Settings** in `settings/uploads.json`: `uploads.image_max_edge_local` (1024), `uploads.image_max_edge_hosted` (1568; 0 sends as stored), `uploads.image_quality` (85), each a person's own; and for the install, `uploads.image_max_pixels` (the largest image Keystone decodes, a guard against an image that would take gigabytes of memory) and `uploads.image_pixels_per_token_local` and `_hosted` (1024 and 750, only for the estimate the inspector shows).
5. **The limit by class.** `local` takes the local limit; `hosted` and `trusted` take the hosted one (a trusted model runs somewhere else, and its provider's own limits are a hosted provider's). A call is built once for its whole route, so it takes the smallest limit of the models it may reach, 0 counting as no limit. The choice is one function, `imageEdge` in `internal/turn/uploads.go`, that takes the model and the limits: the per-model `image_max_edge` the owner wants later plugs in there, once the other lane's change to `internal/models` is merged.
6. **The record.** Each image a call sent says the size it went at, the size it was stored at, and about how many tokens, in `uploads.Given`; the turn inspector's "Images and files" shows it.
7. **The screen**, provisional on the settings mockups: Settings, Chats, Photo size, with a choice for local models and one for cloud models: Small (768 px), Medium (1024 px), Large (1568 px), High detail (2576 px) and Original, each with about how many tokens a phone photo costs at that size. The quality stays on General.
8. **Tests**: scaling, never enlarging, EXIF rotation, the same bytes from the store on every call, the choice by class and by route, an image that cannot be read passing through, the store's rows going with the upload; the screen's pure parts in `web/app/test`. Invented images only, drawn in the tests.

Left for later: the per-model override (after the models lane merges); WebP, which would need `golang.org/x/image`; an image sent in a message with its bytes (only API clients do it) is sent as it is.

### Result (core lane, November 29, 2026)

Provisional on the settings mockups (P1-07) for the screen, and on the owner's own look at a photo on his Mac mini; the server side is built and proven.

- Built as planned: `internal/uploads/shrink.go` (`ImageSize`, `Shrink`, `Sized`, `Tokens`, the area-averaging scaler), `exif.go` (the orientation tag and the eight turns), `variants.go` (`Variants`, `GetVariant`, `KeepVariant`, `sizedFor`), `Route.Image` and the size fields of `Given` in `prepare.go`, the setting names in `options.go`, migration `20261129T160000_upload_variants.sql` with its trigger, `internal/turn/photosize.go` (`imageEdge`, `leastEdge`, `routeImageEdge`, `Runner.imageSize`, the once-only log), two lines in `internal/turn/uploads.go`, six settings in `settings/uploads.json`, and the screen: `PhotoSettings.tsx`, `photoSize.ts`, `photo-size.css`, a `photo` icon, the Photo size row in Settings, Chats, and the inspector's sizes in `Attachments.tsx`. Decisions 0985 and 0986. No new module.
- Defaults: 1024 px for local models, 1568 px for hosted and trusted ones, JPEG quality 85; at most 60 million pixels decoded; the token estimate at 1024 pixels a token for both.
- The proof: `TestAPhotoGoesToEachModelAtItsClasssSize` in `internal/turn` (a 1600 by 1200 photo reaches a local model at 1024 by 768 and a hosted one at the person's 600, the same bytes on a later turn, as stored at 0, the stored upload untouched, the record's sizes and tokens), and in `internal/uploads` the scaling, never enlarging, the EXIF turns, transparency, the unreadable images, the kept sizes and their removal. `npm test` in `web/app` covers the screen's choices and the inspector's words.
- Seen in the browser on the test tenant, on a server of its own on port 9187 with a data folder in the worktree (removed afterwards): Settings, Photo size at desktop width in light and at phone width in dark, and a choice kept (`uploads.image_max_edge_hosted` set to 2576). The inspector's sizes were not seen in a browser: no model on the test tenant can see images.
- The per-model size: `imageEdge(m models.Model, lim imageLimits) int` in `internal/turn/photosize.go` is the one place it plugs in, once `internal/models` has `image_max_edge`.
- Not done: WebP; an image sent with its own bytes; the owner's live check (a photo in a chat on his Qwen, its prompt tokens and reply time).
- See `docs/journal/2026-11-29-core-021.md` and `docs/architecture/uploads.md`.
