package main

// A chat's debug file (decision 1024): the package has a doc, and serves
// one route. It holds a person's content, so the admin's packages may not
// reach it (adminisolation.go).
func init() {
	componentDocs["internal/debugfile"] = "docs/architecture/debug-file.md"
	networkAllowed["internal/debugfile"] = "the debug file route's handler, served by the server; it opens no connection"
}
