// Package skills holds the skills that ship with kdraigo-mcp. They live in
// the plugin folder (plugin/skills/<name>/SKILL.md), the layout Grok Build
// and Claude Code plugins read, so the plugin and the binary carry the same
// files. They are embedded so install-skill writes the version that matches
// the binary, offline, instead of whatever is on the main branch.
package skills

import "embed"

// FS holds one <name>/SKILL.md per skill, with name and description front
// matter.
//
//go:embed */SKILL.md
var FS embed.FS
