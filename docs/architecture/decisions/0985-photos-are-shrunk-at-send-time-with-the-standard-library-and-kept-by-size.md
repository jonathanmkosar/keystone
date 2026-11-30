# 0985. Photos are shrunk at send time, with the standard library, and kept by size

November 29, 2026 · decided in P9-06

## The question

A full phone photo, about 4032 by 3024, cost the owner's local model about 12,000 prompt tokens, and is sent again with every later turn of its chat. Photos must be made smaller before they reach a model. When is a photo shrunk, with what, into what format, and how does every turn send the same bytes?

## The decision

- **At send time, never at upload.** The stored upload is the file as it came: the chat shows it, it downloads whole, its SHA-256 is its id. When `uploads.Prepare` reads an image upload's bytes for a call, it asks for the image at the call's `ImageSize` (`sizedFor` in `internal/uploads/variants.go`).
- **The standard library only.** `image/jpeg`, `image/png` and `image/gif` decode; a scaler of Keystone's own (`shrinkRGBA` in `shrink.go`) averages, for each output pixel, the source pixels it covers, weighted by how much of each it covers; a short reader (`exif.go`) finds the EXIF orientation tag in a JPEG's markers. No module is added; `golang.org/x/image` was the other choice.
- **Upright.** A JPEG is turned by its EXIF orientation, all eight of them, after it is scaled, so an iPhone photo, stored sideways with a tag, is sent upright. A sideways photo already within the size is written again at its own size only to turn it.
- **Never enlarged.** An image whose long edge, as seen, is within the size and that needs no turning goes as stored, and so does every image at size 0.
- **The format follows the source.** A JPEG is written back as a JPEG at `uploads.image_quality` (85). A PNG or a GIF is written as a PNG: it keeps transparency, and a PNG is most often a screenshot or a diagram, whose text JPEG would blur. The tokens follow the pixels, not the bytes, so a photo saved as a PNG costs the same tokens at the same size, in more bytes.
- **What cannot be read goes as stored.** A WebP (the standard library has no decoder), a broken file, or an image with more pixels than `uploads.image_max_pixels` (60 million, a guard against a small file that would take gigabytes to decode) goes as it did before this item, and the turn logs why, once per image while the server runs.
- **Each size is kept once.** `upload_variants`, in the tenant's database, holds an upload's bytes at each long edge and quality. The next call reads them, so every turn of a chat sends the same bytes and the provider's prompt cache (Ollama's and Anthropic's) holds; a row with no bytes says "send as stored", so a small photo is not decoded at each call. An unreadable image has no row and is tried again. A trigger on `uploads` removes an upload's sizes when the last upload of those bytes goes, by `Remove` or by its chat's cascade. Being rows in the tenant's database, the sizes are encrypted at rest with it ([encryption.md](../encryption.md)).

## Why

- Shrinking at upload would lose the original, which the person may want whole, and would fix one size for every model, when a local model and a cloud one want different sizes and a person may change their mind.
- Area averaging is the right filter for making an image smaller: every source pixel counts, there is no ringing at edges, and for the large ratios of a phone photo (four to one) it looks as good as CatmullRom, which shines at small ratios and enlarging, neither of which happens here. It is fifty lines, tested here, and costs about a tenth of a second for a 12-megapixel photo, once.
- A module would bring WebP and a choice of filters, and with them a dependency to keep up and a decision on its licence. WebP from a phone is rare (an iPhone hands Safari a JPEG), and it still goes, as stored.
- The cache matters as much as the size: a photo shrunk again with other bytes on a later turn would break the provider's prompt cache from that point on. Go's encoders are deterministic, so the bytes would match anyway on one build; the stored row makes it hold across builds, and saves the work.

## What it costs

- A WebP is not shrunk. Adding `golang.org/x/image/webp` later closes that without changing anything else.
- The tenant's database grows by the size of each shrunken photo at each size used, a few hundred kilobytes each; it goes with the upload.
- A JPEG within the size but sideways loses a little quality to being written again; the alternative was a sideways photo.
- An image sent in a message with its own bytes, which only an API client does, goes as it is.
