package main

// Research proposed in the middle of a reply (P8-08). Its proof is in
// `go test ./internal/research` (propose_test.go), which the check `tests`
// runs; these are its files' docs.
func init() {
	componentDocs["internal/turn/proposeresearch.go"] = "docs/architecture/research-mode.md"
	componentDocs["internal/research/propose.go"] = "docs/architecture/research-mode.md"
	componentDocs["web/app/src/proposedWords.ts"] = "docs/architecture/research-mode.md"
}
