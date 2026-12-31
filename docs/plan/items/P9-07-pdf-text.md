# P9-07. The text of a PDF

Status: done
Lane: chats
Depends on: P9-01, P9-02
Owner gate: none
Scope: Asked for by the owner on December 31, 2026. A model that takes no files is given a PDF's words, a project takes PDFs as knowledge files, and code a model runs can read one. P9-02 had left it for later.
Proof: `go test ./internal/pdftext ./internal/uploads`, and the projects test in `./internal/turn`.

See `docs/architecture/pdf-text.md`.

## Built, December 31, 2026 (chats journal of that day, decision 1127)

Left out: the words in a picture of a page. A scan is refused with the reason, or sent whole to a model that takes files.
