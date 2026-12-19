package main

// Calls with no chat (P22-03): aside.Choose asks routing.Plan with the
// sensitive mark always set, and aside.Run refuses a model that is not
// local or trusted a second time, whatever chose it. The package enforces
// rule 3 for every call Keystone makes outside a chat, and takes its rules
// and names as arguments so that no setting can widen it.
func init() {
	componentDocs["internal/aside"] = "docs/architecture/aside-calls.md"
	fixedRuleGuards["rules.sensitive_content"] = append(fixedRuleGuards["rules.sensitive_content"], "internal/aside")
}
