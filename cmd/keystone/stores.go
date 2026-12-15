package main

// The knowledge store adapters this binary can open. Each registers itself
// by name when it is imported, and the knowledge.adapter setting picks one.
import (
	_ "keystone/internal/knowledge/builtin"
	_ "keystone/internal/knowledge/waymarks"
)
