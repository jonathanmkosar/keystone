# The text of a PDF

`internal/pdftext` reads the words out of a PDF with the standard library alone (P9-07, decision [1127](decisions/1127-a-pdfs-words-are-read-here-with-the-standard-library.md)). `Read(ctx, data, Limits)` returns them, or one of five errors whose text is shown to a person.

## What it reads

| File | What |
| --- | --- |
| `objects.go` | The objects a PDF is made of. |
| `doc.go` | Where each object is: the old table, the newer streams, and objects packed inside streams. When a table is missing or wrong, the whole file is looked through for them. The pages, in order. |
| `filters.go` | The packings: Flate, LZW, ASCII85, hex and run-length, and the rows packed as differences. A picture's own packing is not read. |
| `crypt.go` | A lock that opens with no password, which only asks a program not to print or change the file: RC4 and AES, old and new. One that needs a password is refused. |
| `fonts.go`, `encodings.go` | Which letter each code is: the font's own table first, then its named glyphs, then the usual codes. How wide each is. |
| `page.go` | Where each letter stands, with drawings inside drawings and what was typed into a form's fields. |
| `layout.go` | Letters into words, lines, columns and rows. |

## How it is laid out

- With more than one page, each starts with a line `[page 3]`, so a model can say where it read something.
- Letters nearer than 0.16 of their size are one word. A gap of 1.4 of their size parts two cells, with a tab.
- Two columns are read one after the other only when both are prose: four lines or more on each side, of 18 letters or so. Otherwise a line is read across, so a statement drawn column by column still has its date, its words and its amount on one line.
- Text up the side of a page comes after the rest. Hebrew and Arabic lines are put in the order they are read.

## Bounds

A PDF comes from anywhere. Every loop and depth has a bound, no stream may unpack to more than 128 MB nor a file to more than 512 MB, a reading stops at its deadline, and a panic is an error of that file alone. The tests change bytes of good files at random 4,000 times, and hold nine files made to loop, nest or swell.

## Where it is used

- **Chats** ([uploads.md](uploads.md)): read when a PDF is added, and kept with the upload. A model that takes files still gets the file whole; any other gets the words, as a text file's. A PDF kept before this is read the first time a call wants it.
- **Projects** ([projects.md](projects.md)): a PDF is a knowledge file, by its words.
- **Code a model runs**: `read` gives it a PDF's words.

| Setting | Default | What |
| --- | --- | --- |
| `uploads.document_max_pages` | 2000 | The most pages read. The text says how many were left out. |
| `uploads.document_read_time` | 30s | The longest one reading may take. |

## How well it reads

It was compared on December 31, 2026 with Apple's own reader on the Mac, on some 110 PDFs that come with macOS and its programs or were made for the test: licences in 40 languages, the Bash manuals from TeX and groff, and files made by Chrome, by CUPS and by Apple's own writer, one of them locked. In the licences in European languages, Thai and Vietnamese every word was the same. In Hindi 94 of 100 were, and in Arabic 96. 310 pages took 0.12 seconds.

## What it does not read

- A scan, or words inside a picture.
- A Japanese, Korean or Chinese font that names Adobe's list of characters and carries no table of its own: refused, as the letters are not in the file. Those that carry the table are read.
- Arabic comes as the shapes that were printed, not the letters as typed.
- The headings, lists and links a newer PDF may mark. Only what is printed is read.
