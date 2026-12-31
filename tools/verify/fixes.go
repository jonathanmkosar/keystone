package main

// What went wrong, and its fixes (P27-01, decision 1122). The list is each
// person's own, and no fix may name a setting of the approval rule, which
// the test in internal/fixes reads.
func init() {
	componentDocs["internal/fixes"] = "docs/architecture/fixes.md"
	fixedRuleGuards["rules.tenant_isolation"] = append(fixedRuleGuards["rules.tenant_isolation"], "internal/fixes")
}
