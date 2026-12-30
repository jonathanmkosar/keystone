package main

// The morning brief and what it is written from (P22-07 to P22-09). Each
// keeps its rows inside one tenant's store. internal/state and
// internal/problems read no setting and open no connection, so they are
// guards of fixed rule 1.
func init() {
	const doc = "docs/architecture/brief.md"
	componentDocs["internal/brief"] = doc
	componentDocs["internal/state"] = doc
	componentDocs["internal/problems"] = doc
	componentDocs["internal/turn/heard.go"] = doc
	componentDocs["internal/connectors/agenda.go"] = doc
	componentDocs["internal/signals"] = "docs/architecture/signals.md"
	componentDocs["internal/knowledge/facts"] = "docs/architecture/facts.md"
	componentDocs["internal/knowledge/replaced.go"] = "docs/architecture/facts.md"
	componentDocs["internal/turn/facts.go"] = "docs/architecture/facts.md"
	componentDocs["internal/turn/aside.go"] = "docs/architecture/aside-calls.md"
	networkAllowed["internal/brief"] = "the brief's and the list's routes' handlers, served by the server; it opens no connection"
	networkAllowed["internal/signals"] = "opens no connection: internal/google does, through the client it is given; its tests ask a stand-in Google on this machine"
	fixedRuleGuards["rules.tenant_isolation"] = append(fixedRuleGuards["rules.tenant_isolation"], "internal/state", "internal/problems")
}
