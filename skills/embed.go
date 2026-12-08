package skills

import _ "embed"

// Kerf is the bundled agent skill markdown printed by `kerf skill`.
//
//go:embed kerf/SKILL.md
var Kerf string
