// Package fixture compiles the sorting trial's cases into the binary: 120
// invented emails with their right answers, the prompt, and trial.json with
// the bar (P22-01).
//
// Everything in this folder is invented. Every address ends in .example.
// The loader that reads it is internal/cases.
package fixture

import "embed"

// FS holds trial.json, prompt.md and the cases folder.
//
//go:embed trial.json prompt.md cases/*.json
var FS embed.FS
