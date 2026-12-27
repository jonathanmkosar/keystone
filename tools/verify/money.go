package main

// Money (P30, decisions 1102 to 1105). internal/money keeps its rows inside
// one tenant's store, reads no setting and opens no connection, so it is a
// guard of fixed rule 1.
func init() {
	const doc = "docs/architecture/money.md"
	componentDocs["internal/money"] = doc
	componentDocs["internal/money/simplefin"] = doc
	componentDocs["internal/moneyapi"] = doc
	componentDocs["internal/turn/money.go"] = doc
	fixedRuleGuards["rules.tenant_isolation"] = append(fixedRuleGuards["rules.tenant_isolation"], "internal/money")
}
