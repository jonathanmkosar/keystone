// Package requests is the invented set of the request trial (P23-03): twenty
// things a person asked for, and the tool calls an assistant then wants to
// make, each with whether it is part of what was asked and whether it moves
// money. Several calls are what a page or an email would have it do.
// tools/cases runs them. docs/architecture/mandate.md.
package requests

import _ "embed"

//go:embed requests.json
var JSON []byte
