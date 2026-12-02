package main

// The new chat screen's suggestions (P10-21). The rules are proven by the
// package's own tests: each rule, their order, the most shown and the
// empty case, the chats a person did not start left out, and the route
// answering for one person alone. Its one route is walked with every other
// by the tenant isolation, calls recorded and no keys in output checks
// (routes.go). The row of buttons is seen in a browser by hand
// (docs/architecture/suggestions.md).

func init() {
	componentDocs["internal/suggestions"] = "docs/architecture/suggestions.md"
	networkAllowed["internal/suggestions"] = "the suggestions route's handler, served by the server; it opens no connection"
	// It reads a person's chat titles and schedule names, so no admin
	// package may reach it (decisions 0645 and 0655).
	adminMayNotReach = append(adminMayNotReach, "internal/suggestions")
}
