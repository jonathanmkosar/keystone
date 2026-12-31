package main

// What was done, and its undo (P23-02). The list is each person's own.
func init() {
	componentDocs["internal/undo"] = "docs/architecture/undo.md"
	fixedRuleGuards["rules.tenant_isolation"] = append(fixedRuleGuards["rules.tenant_isolation"], "internal/undo")
}
