// Package home carries the canonical agents-home content (the constitution
// and skill packs) inside the binary, so a fresh machine needs no clone.
// Memory is deliberately not embedded: it is machine-local and private.
package home

import (
	"embed"
)

// Files holds AGENTS.md and the whole skills tree as of the build.
//
//go:embed AGENTS.md
//go:embed skills
var Files embed.FS
