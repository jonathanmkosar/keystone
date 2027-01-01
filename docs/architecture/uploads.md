# Uploads

Folders: `internal/uploads`, `internal/turn/uploads.go`, and on the screen `web/app/src` (`Attachments.tsx`, `uploads.ts`, `uploads.css`). Item P9-02. Photo size (P9-06): `internal/uploads/shrink.go`, `exif.go` and `variants.go`, `internal/turn/photosize.go`, and on the screen `PhotoSettings.tsx`, `photoSize.ts` and `photo-size.css`.

The files and images a person adds to a chat: kept in the tenant's `files/` folder under their SHA-256, with a row in the tenant's database and the text read from text files; readied for each model call as the models its route can reach can take them; served back to their own tenant only. The rule: **an image never reaches a model whose registry entry does not say it can see.**

## The store

`internal/uploads`, decision [0380](decisions/0380-an-upload-is-kept-by-its-hash-and-tied-to-its-chat.md).

- **A file is named by its hash.** `Add` writes the bytes to `Store.Files()`, the tenant's `files/` folder as an `os.Root`, under their SHA-256 in lower-case hex, under another name first and then renamed. The hash is the upload's id, and the `ref` a message's image or file block names it by. The name the person's browser gave is cleaned to one line (`cleanName`) and kept to show and to tell a model; it is never a path.
- **It is tied to its chat** in `chat_files`, the chat record's table ([chat.md](chat.md)), so deleting the chat removes the file when no other chat holds it.
- **A row in `uploads`** (migration `20261125T213700_uploads.sql`), keyed by the chat and the hash: the name, the kind, the media type, the size, the text read, and when. The same file added to one chat twice is one row.
- **`Remove`** takes an upload off a chat, and its file when no other chat holds it. It is refused (`ErrInUse`) while a message of the chat names it: it goes with the chat.
- **`Blocks`** checks a message as it is sent (`checkSend` in the turn calls it): a block that names a file must name an upload of the same chat, and is written as the upload says. An image upload is always an image block, anything else a file block with the upload's name and type, whatever the client sent.

The package reads no setting; `Options` and `Words` are passed in. It imports `net/http` for its routes and for `http.DetectContentType`, and opens no connection.

## What is taken

| Kind | Known by | Reaches a model |
| --- | --- | --- |
| `image` | its bytes: a type in `uploads.image_types` | as an image, only when every model the call can reach can see |
| `text` | its ending in `uploads.text_extensions`, and being UTF-8 with no zero bytes | its text, as an attachment, to any model |
| `document` | its bytes: a type in `uploads.document_types` | whole, as a file, when every model the call can reach takes files; otherwise its text, as a text file's |

Anything else is refused with a reason a person can act on, and so is an empty file or one larger than `uploads.max_bytes`. An SVG is text to the sniffer, so it is never an image.

## The text read

`Extract`, decision [0381](decisions/0381-text-is-read-with-the-standard-library-and-a-pdf-is-sent-whole.md). Plain text, Markdown, code, CSV and JSON as they are, a byte order mark dropped and line ends made `\n`. HTML by a small reader on the standard library: tags out; scripts, styles, comments, `noscript`, `template`, `svg` and a few more dropped with their content; block elements and `br` start lines; a list item starts with a dash; table cells are parted by a bar; character references decoded. The text of a PDF is read by `internal/pdftext` ([pdf-text.md](pdf-text.md), P9-07), and why there is none is kept with the upload as `unread`.

## Into a call

`uploads.Prepare`, called by `Runner.withUploads` in `internal/turn/uploads.go` from `Runner.build` for every model call, before the context builder.

- **The route decides.** `Route.Sees` is true only when every model the call can reach has `vision`, and `Route.Files` only when every one has `files`: a call is built once and sent to whichever model of its route answers, so it is built for the least of them, as for sensitive content (decision [0323](decisions/0323-past-chats-reach-a-call-for-the-least-of-its-route.md)).
- **An image** goes as its bytes when the route sees, and otherwise `uploads.image_withheld_note` stands in its place. So does one sent in the message with its bytes. An image in a tool's result goes the same way, with `uploads.tool_image_withheld_note` in its place, since the person did not attach it.
- **A text file's block** becomes `uploads.file_marker`, and its text, cut to `uploads.text_max_chars` with `uploads.text_cut_note`, goes under `uploads.file_heading` into `contextbuild.Input.Attached`, after the attached chats (P5-06): one item each, the newest file first, each file once, with the label `file: <name>` and the ref `upload:<id>`. The context builder packs attachments within `chats.context_attached_percent` and records each with its tokens ([context.md](context.md)).
- **A document** goes as its bytes, as a file block, when the route takes files. Otherwise its text goes as a text file's does, and when none could be read `uploads.document_withheld_note` stands in its place, and the person is told why.
- **What is no longer stored** is withheld with the same notes and recorded as missing. `Prepare` never fails, and never sends what it could not check.

Each message keeps as many blocks as before, so an index into the branch, such as a pin's, still holds. The result is the same bytes for the same branch and route, so the start of the call caches as before ([caching.md](caching.md)).

**The record.** What each call was given, and what was withheld and why, is an `uploads.Call`, kept in `upload_calls` by turn and step. `GET /chats/{id}/turns/{turn}/inspect` returns it as `uploads` ([inspector.md](inspector.md)), and the chat's notices are made from it.

## Photo size

P9-06, asked for by the owner on November 29, 2026, after a full iPhone photo cost his local model (Qwen on a Mac mini, through Ollama) about 12,000 prompt tokens on every turn of its chat. Decisions [0985](decisions/0985-photos-are-shrunk-at-send-time-with-the-standard-library-and-kept-by-size.md) and [0986](decisions/0986-a-photos-size-follows-the-class-of-each-model-its-call-may-reach.md).

- **At send time.** The stored upload is never changed: the chat shows it and it downloads whole. When `Prepare` sends an image upload, it asks for it at `Route.Image`, an `uploads.ImageSize` (`MaxEdge`, `Quality`, `MaxPixels`, `PixelsPerToken`).
- **`Shrink`** (`shrink.go`) scales the image so its long edge, as it is seen, is at most `MaxEdge`, never larger than it is, by area averaging (each output pixel the weighted mean of the source pixels it covers); turns a JPEG upright by its EXIF orientation (`exif.go`, all eight values); and writes a JPEG back as a JPEG at `Quality`, a PNG or a GIF as a PNG, which keeps transparency and a screenshot's text. An image within the size and upright, or any at `MaxEdge` 0, goes as stored. One that cannot be read (a WebP, a broken file, or more than `MaxPixels`) goes as stored, and the turn logs why once while the server runs. The standard library only.
- **Kept by size** (`variants.go`): `upload_variants` (migration `20261129T160000_upload_variants.sql`) holds an upload's bytes at each long edge and quality, or a row with no bytes for "send as stored", so every turn of a chat sends the same bytes and the provider's prompt cache holds. An unreadable image has no row. A trigger removes an upload's sizes with the last upload of its bytes, by `Remove` or by its chat's deletion. They are encrypted at rest with the tenant's database.
- **Which size** (`internal/turn/photosize.go`): `imageEdge` gives a `local` model `uploads.image_max_edge_local` and a `hosted` or `trusted` one `uploads.image_max_edge_hosted`; a call takes the smallest of its route's models (`routeImageEdge`), 0 counting as no limit. `imageEdge` is where a registry entry's own `image_max_edge` will win, once `internal/models` has one.
- **The record.** Each image a call sent says, in `uploads.Given`, the size it went at (`width`, `height`), the size stored (`from_width`, `from_height`), about how many tokens (`tokens`, from `uploads.image_pixels_per_token_local` or `_hosted` by the call's model), and why the stored bytes went (`kept`: original, small or unreadable, with `unread`). The inspector's Images and files says it: "sent at 1024 × 768, shrunk from 4032 × 3024, about 770 tokens" (`sentImageWords` in `photoSize.ts`).
- **The screen**, Settings, Chats, Photo size (`/settings/photos`), since decision [1016](decisions/1016-a-models-row-in-plain-words-photo-size-as-two-dropdowns-and-the-sign-in-card.md) from the owner's canvas board "Settings: models and photo size in words": one card with two rows, "For the model at home" and "For cloud models", each a dropdown of Small (768 px), Medium (1,024 px), Large (1,568 px), High detail (2,576 px) and Original, with about how many tokens a full phone photo costs at the chosen size on a quiet line under it, and the default named when another size is chosen; a value typed on General shows as the person's own size. A third row in the same card, "Quality of a shrunken photo", is a dropdown for `uploads.image_quality`: Low 60, Medium 75, High 85 (the default) or Highest 95. Before it the screen was two groups of five radio rows, each with its estimate, and the quality was only on General, where it still is too; the settings and their values did not change. [web.md](web.md) has the screen's parts, under "Photo size as two dropdowns".

## Routing by capability

Decision [0382](decisions/0382-a-turns-image-asks-its-route-for-vision.md). Before a chat turn is routed, `mediaOf` reads whether the turn's own message holds an image, and whether an earlier message of its branch does. `planRoute`, which `Runner.routed` calls in place of `routing.Plan`, asks the route for vision (`routing.Ask.Needs`) when the turn's message holds an image, or when an earlier one does and the chat's model can see.

- The chat's model can see: the route is it and the fallbacks that can see.
- It cannot, and a fallback can: the route starts at the first fallback that can. The person is told, and the turn writes the chat's own model on its row, so the next turn goes back to it (`turnMedia.chatModel`).
- None can: the route is planned without vision, every call leaves the images out, and the person is told.

**A picture a tool returns** (P7-13, `internal/turn/pictures.go`, decision [1131](decisions/1131-a-connectors-picture-is-kept-as-an-upload.md)) is added as an upload of the chat, named after the tool, and the tool's result names it by its ref. From there it is like any photo of the chat. `ReadImage` reads it whole first, and one that is broken, larger than `uploads.image_max_pixels` or a WebP is not kept: it could not be made smaller, and a provider that refused it would refuse every later message of the chat. Before the turn's next call, `goSeeing` plans the route again with the rule for an earlier image, so fallbacks that cannot see drop out behind a model that can. The turn does not move to another model for it: a model that cannot see reads the note and can say so.

**The last lock** (decision [0383](decisions/0383-the-adapters-refuse-an-image-to-a-model-without-vision.md)): each of the three real adapters refuses, before anything is sent, a request that holds an image for an entry without `vision`, with the seam's `invalid`, which no fallback takes. `seam.Images` counts a request's image blocks.

## Notices

`uploads.Notices` reads, for each turn of a chat, from its first call: each image or document of the person's message that was withheld (`withheld`), and whether a fallback answered to see an image (`moved`), each with a sentence for the person. `GET /chats/{id}/uploads` returns them with the uploads, and the chat screen draws each above the reply of its turn.

## The routes

| Route | What it does |
| --- | --- |
| `POST /api/v1/chats/{id}/uploads?name=` | Upload a file. The body is its bytes. 201 with the upload, or 200 when the chat had the same file. 400 `bad_upload` for a file that is not taken, 413 `too_large` past `uploads.max_bytes` |
| `GET /api/v1/chats/{id}/uploads` | The chat's uploads, each marked when a message holds it, and the notices about its replies |
| `GET /api/v1/chats/{id}/uploads/{upload}` | One upload, with the text read from it |
| `GET /api/v1/chats/{id}/uploads/{upload}/content` | Its bytes. An image as itself, inline; anything else, an HTML page included, as `application/octet-stream` and an attachment. Every answer carries `Content-Security-Policy: default-src 'none'; sandbox`, and may be cached privately, since an id's bytes never change |
| `DELETE /api/v1/chats/{id}/uploads/{upload}` | Take it off the chat. 409 `in_use` while a message holds it |
| `GET /api/v1/uploads/limits` | What may be uploaded, for the composer |

Each acts on the store the API shell resolved from the session, so another tenant's chat and upload are not found (404). The upload route takes a body as large as `uploads.max_bytes`, which may be more than `server.max_body_bytes`: `api.Route.MaxBodyBytes`, decision [0384](decisions/0384-a-route-may-take-a-larger-body.md).

## The screen

Provisional until the workspace mockups (P1-06) are approved: built from the design tokens, after the composer of `design/screens/MainDark.html` (its "Add files or a chat" button) and the attached chat's chip in `Home.html`.

- **The composer** (`Composer.tsx` with `useAttachments`, `AttachButton` and `AttachChips` from `Attachments.tsx`): a plus button opens the file picker, limited to what `GET /uploads/limits` takes; files dropped on the composer are taken too, with an accent border while they are over it. Each file is a chip with its ending, name and size, and a remove button. A file the limits refuse is not taken, and the reason is shown under the chips. A message may be files alone.
- **Sending** (`messageWith` in `uploads.ts`, through `send` in `turns.ts`): the files are uploaded when the message is sent, then the message goes with their blocks first and the words last. A refusal from the server is the turn's error, as any send's.
- **The person's message** (`SaidMedia`): images as thumbnails from the content route, opening whole in a new tab; other files by name, as downloads.
- **The notice** (`ReplyNotices`): above a reply, a line with the server's sentence; dashed in the accent for a withheld image or file.
- **The inspector**: the attachments part lists each file's text with its tokens, and a section, "Images and files", says what the first call was given of each and why anything was withheld.

The content security policy (`default-src 'self'`) allows the thumbnails, which come from Keystone's own address, and refuses `blob:` images, so a chip shows no thumbnail before sending.

## Settings

In `settings/uploads.json`, lane `uploads`.

| Setting | Scope | Default | What it does |
| --- | --- | --- | --- |
| `uploads.document_max_pages` | install | 2000 | The most pages of a PDF read |
| `uploads.document_read_time` | install | 30s | The longest reading one PDF may take |
| `uploads.max_bytes` | install | 26214400 | The largest file one upload may be |
| `uploads.image_types` | install | png, jpeg, gif, webp | The image types taken, known by their bytes |
| `uploads.text_extensions` | install | `.txt`, `.md`, `.csv`, `.json`, `.html`, code and more | The endings of the text files taken |
| `uploads.document_types` | install | `application/pdf` | The document types taken |
| `uploads.text_max_chars` | tenant | 60000 | The most characters of one file's text in a call |
| `uploads.file_heading` | tenant | a sentence with `{name}` | Before a file's text, with the attachments |
| `uploads.file_marker` | tenant | a sentence with `{name}` | In the message, where a text file was |
| `uploads.text_cut_note` | tenant | a sentence with `{name}` and `{chars}` | After a file's text that was cut |
| `uploads.image_withheld_note` | tenant | a sentence with `{name}` | In place of an image, for a call that cannot see |
| `uploads.tool_image_withheld_note` | tenant | a sentence with `{name}` | In place of an image a tool returned, for a call that cannot see |
| `uploads.document_withheld_note` | tenant | a sentence with `{name}` | In place of a document, for a call that takes no files |
| `uploads.image_max_edge_local` | tenant | 1024 | The long edge of a photo sent to a local model; 0 sends it as stored |
| `uploads.image_max_edge_hosted` | tenant | 1568 | The long edge of a photo sent to a hosted or trusted model; 0 sends it as stored |
| `uploads.image_quality` | tenant | 85 | The JPEG quality of a shrunken photo, 1 to 100 |
| `uploads.image_max_pixels` | install | 60000000 | The largest image decoded to be shrunk; a larger one goes as stored |
| `uploads.image_pixels_per_token_local` | install | 1024 | For the token estimate shown, a local model |
| `uploads.image_pixels_per_token_hosted` | install | 1024 | For the token estimate shown, a hosted or trusted model |

## Checked by

- `go test ./internal/uploads`: a file is kept under its hash, tied to its chat and named once; kinds are known by their bytes or ending, and anything else is refused; text is read and HTML read as its words; an upload a message holds cannot be removed, and deleting the chat removes its files; another tenant reads nothing, and a path-like name is refused; `Prepare` sends an image only to a route that sees, anywhere in the branch, puts a file's text in the attachments newest first and cut, sends a document only to a route that takes files, and withholds what is gone; the routes, through the API shell, with a body larger than the shell's own limit.
- `go test ./internal/turn` (`uploads_test.go`): an image never reaches the model without vision, as the model picked, behind a fallback, or as an earlier turn; a turn whose model cannot see goes to the fallback that can, with the image's bytes, and the chat keeps its model; the file's text is in the call and in the inspector's attachments part; a call is readied for the least of its route; a message names only an upload of its own chat.
- `go test ./internal/uploads` (`shrink_test.go`, P9-06): a photo shrinks to its long edge and keeps its shape; nothing is enlarged; a sideways phone photo is turned upright, in either byte order, and each of the eight orientations puts the stored corner where EXIF says; shrinking averages every pixel; a PNG stays a PNG with its transparency; a WebP, a broken file and an image past the pixel limit go as stored; each size is kept, the next call sends the kept bytes, and made again they are the same; the sizes go with the last upload of their bytes.
- `go test ./internal/turn` (`photosize_test.go`): the edge by class and the smallest of a route; through a turn, a photo reaches a local model at 1024 and a hosted one at the person's size, as the same bytes on a later turn, as stored at 0, with the stored upload untouched and the record's sizes and tokens.
- `npm test` in `web/app` (`photoSize.test.ts`): the five choices, the defaults among them, what each says in its dropdown, the line under a dropdown with its estimate and the default, a value set on General, the quality's four choices and its line, the screen's one card with its three rows of one real `select`, and the inspector's words.
- `go test ./internal/adapters/...` (`vision_test.go` in each): each real adapter refuses an image for an entry without vision before anything reaches a stand-in server, and sends one in its provider's form for an entry with it.
- `go test ./internal/api` (`bodylimit_test.go`): a route may take a larger body; the others keep the handler's limit.
- `go test ./internal/turn` (`pictures_test.go`, P7-13): a connector's picture reaches the model that sees, in the turn and in the next, with a fallback that cannot see behind it; the chat, the stream and the tool's record name it and do not hold its bytes; a model that cannot see gets the note; a broken one, and what is no picture, is not kept.
- `verify`, `uploads` ([tools.md](tools.md)): the same proof through the running API, with the audit log searched, and the three real adapters as the server builds them.

## Not here yet

- The words in a picture of a page: a scanned PDF has none to read.
- Files and images in the test tenant's fixture.
- A thumbnail on a chip before sending, and an upload's progress.
- Pasting an image into the composer.
- Removing an upload from the screen once it is sent: the route refuses it while a message holds it, and the chat's deletion removes it.
- Photo size: a registry entry's own `image_max_edge` (it plugs into `imageEdge`); shrinking a WebP (it needs `golang.org/x/image/webp`); shrinking an image sent in a message with its own bytes.
