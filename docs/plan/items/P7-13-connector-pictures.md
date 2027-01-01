# P7-13. A connector's pictures reach the model

Status: provisional
Lane: agents
Depends on: P7-04, P9-02, P9-06
Owner gate: his look at one photo through his message connector.
Scope: Asked for by the owner on January 1, 2027. An image a connector's tool returns is kept with the chat and shown to a model that can see. It was named and dropped.
Proof: `go test ./internal/tools ./internal/connectors ./internal/uploads`, and `pictures_test.go` in `./internal/turn`.

See "Pictures" in `docs/architecture/connectors.md`, and decision 1131.

## Built, January 1, 2027 (agents journal 081)

Left out: audio and files; a picture held in an embedded resource; WebP, which the standard library cannot read; drawing the picture on the chat screen.
