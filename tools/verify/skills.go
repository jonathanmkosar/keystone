package main

// Skills and hooks (P26, decisions 1096 and 1097). Each package has a doc,
// keeps its rows inside one tenant's store and reads no setting, so each is
// a guard of fixed rule 1. A hook can stop a call and never allow one: what
// it may touch of the approval rule is held by internal/hooks importing
// nothing of it, which the test in internal/hooks reads.
func init() {
	componentDocs["internal/skills"] = "docs/architecture/skills.md"
	componentDocs["internal/hooks"] = "docs/architecture/hooks.md"
	componentDocs["internal/turn/steer.go"] = "docs/architecture/steering.md"
	fixedRuleGuards["rules.tenant_isolation"] = append(fixedRuleGuards["rules.tenant_isolation"], "internal/skills", "internal/hooks")
}
